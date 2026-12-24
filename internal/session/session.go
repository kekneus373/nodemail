package session

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"nodemail/internal/config"
	"nodemail/internal/identity"
	"nodemail/internal/protocol"
	"nodemail/internal/storage"
	"nodemail/internal/transport"
)

const chunkSize = 1024 * 1024

type Server struct {
	cfg      config.Config
	identity *identity.Identity
	store    *storage.Store
}

func NewServer(cfg config.Config, id *identity.Identity, store *storage.Store) *Server {
	return &Server{cfg: cfg, identity: id, store: store}
}

func (s *Server) AuthorizedPeers() map[string]ed25519.PublicKey {
	result := make(map[string]ed25519.PublicKey)
	for _, peer := range s.cfg.Peers {
		key, err := transport.ParsePublicKey(peer.PublicKey)
		if err == nil {
			result[peer.NodeID] = key
		}
	}
	return result
}

func (s *Server) TLSConfig() (*tls.Config, error) {
	certificate, err := s.identity.TLSCertificate()
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		Certificates:          []tls.Certificate{certificate},
		MinVersion:            tls.VersionTLS13,
		ClientAuth:            tls.RequireAnyClientCert,
		InsecureSkipVerify:    false,
		VerifyPeerCertificate: transport.VerifyPeerPublicKey(s.AuthorizedPeers()),
	}, nil
}

func (s *Server) Handle(conn net.Conn) {
	defer conn.Close()
	if err := protocol.Write(conn, protocol.Message{Type: "HELLO", NodeID: s.identity.NodeID}); err != nil {
		return
	}
	hello, err := protocol.Read(conn)
	if err != nil || hello.Type != "HELLO" || hello.NodeID == "" {
		s.writeError(conn, "invalid hello")
		return
	}
	certNodeID, err := peerCertificateNodeID(conn)
	if err != nil || certNodeID != hello.NodeID {
		s.writeError(conn, "authenticated peer identity mismatch")
		return
	}
	for {
		message, err := protocol.Read(conn)
		if err != nil {
			if err != io.EOF {
				s.writeError(conn, err.Error())
			}
			return
		}
		switch message.Type {
		case "OFFER":
			s.handleOffer(conn, hello.NodeID, message)
		case "DATA":
			s.handleData(conn, hello.NodeID, message)
		case "GOODBYE":
			return
		default:
			s.writeError(conn, "unsupported message type")
			return
		}
	}
}

func peerCertificateNodeID(conn net.Conn) (string, error) {
	tlsConn, ok := conn.(*tls.Conn)
	if !ok {
		return "", fmt.Errorf("connection is not TLS")
	}
	state := tlsConn.ConnectionState()
	if len(state.PeerCertificates) == 0 {
		return "", fmt.Errorf("peer certificate missing")
	}
	return state.PeerCertificates[0].Subject.CommonName, nil
}

var safeTransferID = regexp.MustCompile(`^tr-[0-9a-f]{32}$`)

func validTransferID(id string) error {
	if !safeTransferID.MatchString(id) {
		return fmt.Errorf("invalid transfer ID")
	}
	return nil
}

func safeJoin(baseDir, name string) (string, error) {
	base, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	candidate, err := filepath.Abs(filepath.Join(base, filepath.Clean(name)))
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(base, candidate)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes storage directory")
	}
	return candidate, nil
}

func (s *Server) writeError(conn net.Conn, message string) {
	_ = protocol.Write(conn, protocol.Message{Type: "ERROR", Message: message})
}

func (s *Server) handleOffer(conn net.Conn, peerNodeID string, offer protocol.Message) {
	if err := validTransferID(offer.TransferID); err != nil {
		s.writeError(conn, err.Error())
		return
	}
	stagingDir := filepath.Join(s.cfg.Storage.Spool, "incoming")
	if err := storage.EnsureDirectories(stagingDir); err != nil {
		s.writeError(conn, err.Error())
		return
	}
	transfer, err := s.store.RegisterIncoming(
		context.Background(), offer.TransferID, peerNodeID, offer.FileName,
		filepath.Join(stagingDir, offer.TransferID+".part"), offer.Size, offer.Checksum, 50)
	if err != nil {
		if err == storage.ErrDuplicate {
			existing, inspectErr := s.store.Inspect(context.Background(), offer.TransferID)
			if inspectErr == nil && existing.Status == "completed" {
				_ = protocol.Write(conn, protocol.Message{
					Type: "ACK", TransferID: offer.TransferID, Status: "duplicate",
				})
				return
			}
			offset, statErr := os.Stat(existing.StagedPath)
			resumeOffset := int64(0)
			if statErr == nil {
				resumeOffset = offset.Size()
			}
			_ = protocol.Write(conn, protocol.Message{
				Type: "ACK", TransferID: offer.TransferID, Status: "ready", Offset: resumeOffset,
			})
			return
		}
		s.writeError(conn, err.Error())
		return
	}
	_ = transfer
	if offer.Size == 0 {
		file, err := os.Create(transfer.StagedPath)
		if err != nil {
			s.writeError(conn, err.Error())
			return
		}
		if err := file.Close(); err != nil {
			s.writeError(conn, err.Error())
			return
		}
		if err := s.verifyAndComplete(transfer, transfer.StagedPath); err != nil {
			_ = s.store.UpdateTransferStatus(context.Background(), transfer.ID, "failed", err.Error())
			s.writeError(conn, err.Error())
			return
		}
		_ = protocol.Write(conn, protocol.Message{
			Type: "ACK", TransferID: offer.TransferID, Status: "completed",
		})
		return
	}
	_ = protocol.Write(conn, protocol.Message{
		Type: "ACK", TransferID: offer.TransferID, Status: "ready",
	})
}

func (s *Server) handleData(conn net.Conn, peerNodeID string, data protocol.Message) {
	if err := validTransferID(data.TransferID); err != nil {
		s.writeError(conn, err.Error())
		return
	}
	stagingDir := filepath.Join(s.cfg.Storage.Spool, "incoming")
	transfer, err := s.store.Inspect(context.Background(), data.TransferID)
	if err != nil {
		s.writeError(conn, err.Error())
		return
	}
	if transfer.Direction != "incoming" || transfer.PeerNodeID != peerNodeID {
		s.writeError(conn, "transfer does not belong to authenticated peer")
		return
	}
	stagedPath, err := safeJoin(stagingDir, filepath.Base(transfer.StagedPath))
	if err != nil {
		s.writeError(conn, err.Error())
		return
	}
	current, statErr := os.Stat(stagedPath)
	currentSize := int64(0)
	if statErr == nil {
		currentSize = current.Size()
	}
	if transfer.Status == "completed" {
		_ = protocol.Write(conn, protocol.Message{
			Type: "ACK", TransferID: data.TransferID, Status: "completed",
		})
		return
	}
	if data.Offset < currentSize {
		_ = protocol.Write(conn, protocol.Message{
			Type: "ACK", TransferID: data.TransferID, Status: "received", Offset: currentSize,
		})
		return
	}
	if data.Offset > currentSize {
		s.writeError(conn, "received chunk gap")
		return
	}
	file, err := os.OpenFile(stagedPath, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		s.writeError(conn, err.Error())
		return
	}
	if _, err := file.Seek(data.Offset, io.SeekStart); err != nil {
		file.Close()
		s.writeError(conn, err.Error())
		return
	}
	n, err := file.Write(data.Data)
	if err == nil && n != len(data.Data) {
		err = io.ErrShortWrite
	}
	if err != nil {
		file.Close()
		s.writeError(conn, err.Error())
		return
	}
	if err := file.Sync(); err != nil {
		file.Close()
		s.writeError(conn, err.Error())
		return
	}
	if err := file.Close(); err != nil {
		s.writeError(conn, err.Error())
		return
	}
	newOffset := data.Offset + int64(len(data.Data))
	if err := s.store.SetTransferOffset(context.Background(), data.TransferID, newOffset); err != nil {
		s.writeError(conn, err.Error())
		return
	}
	if data.Offset+int64(len(data.Data)) >= transfer.Size {
		if err := s.verifyAndComplete(transfer, stagedPath); err != nil {
			_ = s.store.UpdateTransferStatus(context.Background(), transfer.ID, "failed", err.Error())
			s.writeError(conn, err.Error())
			return
		}
		_ = protocol.Write(conn, protocol.Message{
			Type: "ACK", TransferID: transfer.ID, Status: "completed",
		})
		return
	}
	_ = protocol.Write(conn, protocol.Message{
		Type: "ACK", TransferID: data.TransferID, Status: "received",
		Offset: data.Offset + int64(len(data.Data)),
	})
}

func (s *Server) verifyAndComplete(transfer *storage.Transfer, stagedPath string) error {
	file, err := os.Open(stagedPath)
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return err
	}
	if info.Size() != transfer.Size {
		file.Close()
		return fmt.Errorf("size mismatch: got %d, want %d", info.Size(), transfer.Size)
	}
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	checksum := hex.EncodeToString(hasher.Sum(nil))
	if checksum != transfer.Checksum {
		return fmt.Errorf("checksum mismatch")
	}

	if err := storage.EnsureDirectories(s.cfg.Storage.Archive); err != nil {
		return err
	}
	destinationName := transfer.ID + "-" + filepath.Base(transfer.FileName)
	destination, err := safeJoin(s.cfg.Storage.Archive, destinationName)
	if err != nil {
		return err
	}
	if err := os.Rename(stagedPath, destination); err != nil {
		return err
	}
	return s.store.UpdateTransferStatus(context.Background(), transfer.ID, "completed", "")
}

type Client struct {
	cfg      config.Config
	identity *identity.Identity
	store    *storage.Store
}

func NewClient(cfg config.Config, id *identity.Identity, store *storage.Store) *Client {
	return &Client{cfg: cfg, identity: id, store: store}
}

func (c *Client) SendTo(ctx context.Context, peer config.PeerConfig) error {
	certificate, err := c.identity.TLSCertificate()
	if err != nil {
		return err
	}
	expected := map[string]ed25519.PublicKey{}
	key, err := transport.ParsePublicKey(peer.PublicKey)
	if err != nil {
		return err
	}
	expected[peer.NodeID] = key

	tlsConfig := &tls.Config{
		Certificates:          []tls.Certificate{certificate},
		MinVersion:            tls.VersionTLS13,
		InsecureSkipVerify:    true,
		ServerName:            "localhost",
		VerifyPeerCertificate: transport.VerifyPeerPublicKey(expected),
	}
	conn, err := transport.Dial(ctx, peer.Address, tlsConfig)
	if err != nil {
		return err
	}
	defer conn.Close()

	hello, err := protocol.Read(conn)
	if err != nil {
		return err
	}
	if hello.Type != "HELLO" || hello.NodeID != peer.NodeID {
		return fmt.Errorf("unexpected peer identity")
	}
	if err := protocol.Write(conn, protocol.Message{Type: "HELLO", NodeID: c.identity.NodeID}); err != nil {
		return err
	}

	transfers, err := c.store.ListQueue(context.Background(), "outgoing", "all")
	if err != nil {
		return err
	}
	for _, transfer := range transfers {
		if transfer.PeerNodeID != peer.NodeID {
			continue
		}
		if transfer.Status == "completed" || transfer.Status == "failed" || transfer.Status == "cancelled" {
			continue
		}
		if transfer.NextAttemptAt != "" {
			next, parseErr := time.Parse(time.RFC3339Nano, transfer.NextAttemptAt)
			if parseErr == nil && time.Now().UTC().Before(next) {
				continue
			}
		}
		maxRetries := c.cfg.Reliability.MaxRetries
		if maxRetries <= 0 {
			maxRetries = 10
		}
		if transfer.RetryCount >= maxRetries {
			_ = c.store.UpdateTransferStatus(context.Background(), transfer.ID, "failed", "maximum retry count reached")
			continue
		}
		if err := c.sendTransfer(conn, transfer); err != nil {
			delay := c.cfg.Reliability.RetryDelaySeconds
			if delay <= 0 {
				delay = 30
			}
			nextAttempt := time.Now().UTC().Add(time.Duration(delay) * time.Second).Format(time.RFC3339Nano)
			_ = c.store.ScheduleRetry(context.Background(), transfer.ID, err.Error(), nextAttempt)
			continue
		}
	}
	_ = protocol.Write(conn, protocol.Message{Type: "GOODBYE"})
	return nil
}

func (c *Client) sendTransfer(conn net.Conn, transfer storage.Transfer) error {
	if err := protocol.Write(conn, protocol.Message{
		Type: "OFFER", TransferID: transfer.ID, FileName: transfer.FileName,
		PeerNodeID: transfer.PeerNodeID, Size: transfer.Size, Checksum: transfer.Checksum,
	}); err != nil {
		return err
	}
	ack, err := protocol.Read(conn)
	if err != nil {
		return err
	}
	if ack.Type == "ERROR" {
		return fmt.Errorf("receiver: %s", ack.Message)
	}
	if ack.Type != "ACK" || ack.TransferID != transfer.ID {
		return fmt.Errorf("invalid offer acknowledgment")
	}
	if ack.Status == "duplicate" {
		return c.store.UpdateTransferStatus(context.Background(), transfer.ID, "completed", "duplicate suppressed by receiver")
	}
	if ack.Status != "ready" {
		return fmt.Errorf("receiver status: %s", ack.Status)
	}

	file, err := os.Open(transfer.StagedPath)
	if err != nil {
		return err
	}
	defer file.Close()
	buffer := make([]byte, chunkSize)
	offset := ack.Offset
	if offset < 0 || offset > transfer.Size {
		return fmt.Errorf("invalid resume offset %d", offset)
	}
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	if err := c.store.SetTransferOffset(context.Background(), transfer.ID, offset); err != nil {
		return err
	}
	if err := c.store.UpdateTransferStatus(context.Background(), transfer.ID, "in_progress", ""); err != nil {
		return err
	}
	for {
		n, readErr := file.Read(buffer)
		if n > 0 {
			if err := protocol.Write(conn, protocol.Message{
				Type: "DATA", TransferID: transfer.ID, Offset: offset, Data: buffer[:n],
			}); err != nil {
				return err
			}
			offset += int64(n)
			ack, err := protocol.Read(conn)
			if err != nil {
				return err
			}
			if ack.Type == "ERROR" {
				return fmt.Errorf("receiver: %s", ack.Message)
			}
			if ack.Type != "ACK" {
				return fmt.Errorf("invalid data acknowledgment")
			}
			if ack.Status == "completed" {
				return c.store.UpdateTransferStatus(context.Background(), transfer.ID, "completed", "")
			}
			if ack.Status == "received" {
				if ack.Offset < offset {
					return fmt.Errorf("acknowledgment moved transfer backward")
				}
				offset = ack.Offset
				if err := c.store.SetTransferOffset(context.Background(), transfer.ID, offset); err != nil {
					return err
				}
			}
		}
		if readErr == io.EOF {
			if offset == 0 {
				return c.store.UpdateTransferStatus(context.Background(), transfer.ID, "completed", "")
			}
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}
