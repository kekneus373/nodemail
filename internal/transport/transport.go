package transport

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"net"
	"time"

	"nodemail/internal/identity"
)

func VerifyPeerPublicKey(authorized map[string]ed25519.PublicKey) func([][]byte, [][]*x509.Certificate) error {
	return func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
		if len(rawCerts) == 0 {
			return fmt.Errorf("peer supplied no certificate")
		}
		cert, err := x509.ParseCertificate(rawCerts[0])
		if err != nil {
			return err
		}
		publicKey, ok := cert.PublicKey.(ed25519.PublicKey)
		if !ok {
			return fmt.Errorf("peer certificate does not contain Ed25519 public key")
		}
		nodeID := cert.Subject.CommonName
		if err := cert.CheckSignature(cert.SignatureAlgorithm, cert.RawTBSCertificate, cert.Signature); err != nil {
			return fmt.Errorf("bad TLS certificate: invalid self-signature: %w", err)
		}
		if now := time.Now(); now.Before(cert.NotBefore) || now.After(cert.NotAfter) {
			return fmt.Errorf("bad TLS certificate: certificate is not currently valid")
		}
		derivedNodeID, err := identity.NodeIDForPublicKey(publicKey)
		if err != nil {
			return fmt.Errorf("bad TLS certificate: %w", err)
		}
		if nodeID != derivedNodeID {
			return fmt.Errorf("bad TLS certificate: node ID %q does not match peer public key", nodeID)
		}
		expected, ok := authorized[nodeID]
		if !ok {
			return fmt.Errorf("unauthorized node %q", nodeID)
		}
		if !publicKey.Equal(expected) {
			return fmt.Errorf("peer public key mismatch for node %q", nodeID)
		}
		return nil
	}
}

func ParsePublicKey(encoded string) (ed25519.PublicKey, error) {
	raw, err := base64.RawStdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("invalid public key: %w", err)
	}
	if len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("invalid Ed25519 public key size")
	}
	return ed25519.PublicKey(raw), nil
}

func Listen(ctx context.Context, address string, tlsConfig *tls.Config, handler func(net.Conn)) (net.Listener, error) {
	base, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	listener := tls.NewListener(base, tlsConfig)
	go func() {
		<-ctx.Done()
		listener.Close()
	}()
	return listener, nil
}

func Dial(ctx context.Context, address string, tlsConfig *tls.Config) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	return tls.DialWithDialer(dialer, "tcp", address, tlsConfig)
}
