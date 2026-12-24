package session

import (
	"bytes"
	"context"
	"crypto/tls"
	"net"
	"os"
	"path/filepath"
	"testing"

	"nodemail/internal/config"
	"nodemail/internal/identity"
	"nodemail/internal/storage"
)

func TestTwoNodesExchangeFile(t *testing.T) {
	rootA := t.TempDir()
	rootB := t.TempDir()
	cfgA := config.Default(rootA)
	cfgB := config.Default(rootB)

	idA, err := identity.Create(cfgA.Identity.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	idB, err := identity.Create(cfgB.Identity.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	cfgA.Identity.NodeID = idA.NodeID
	cfgA.Identity.PublicKey = idA.PublicKeyBase64()
	cfgB.Identity.NodeID = idB.NodeID
	cfgB.Identity.PublicKey = idB.PublicKeyBase64()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	address := listener.Addr().String()

	cfgA.Peers = []config.PeerConfig{{
		NodeID: idB.NodeID, Address: address, PublicKey: idB.PublicKeyBase64(),
	}}
	cfgB.Peers = []config.PeerConfig{{
		NodeID: idA.NodeID, Address: address, PublicKey: idA.PublicKeyBase64(),
	}}
	cfgB.Listen = address

	storeA, err := storage.Open(cfgA.Storage.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer storeA.Close()
	storeB, err := storage.Open(cfgB.Storage.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer storeB.Close()

	server := NewServer(cfgB, idB, storeB)
	serverTLS, err := server.TLSConfig()
	if err != nil {
		t.Fatal(err)
	}
	tlsListener := tls.NewListener(listener, serverTLS)
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := tlsListener.Accept()
		if err != nil {
			return
		}
		server.Handle(conn)
	}()

	payload := bytes.Repeat([]byte("m"), 3*1024*1024)
	source := filepath.Join(rootA, "payload.bin")
	if err := os.WriteFile(source, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := storage.EnsureDirectories(cfgA.Storage.Spool); err != nil {
		t.Fatal(err)
	}
	staged, checksum, size, err := storage.StageFile(source, cfgA.Storage.Spool)
	if err != nil {
		t.Fatal(err)
	}
	outgoing, err := storeA.RegisterOutgoing(
		context.Background(), idB.NodeID, "payload.bin", staged, size, checksum, 50)
	if err != nil {
		t.Fatal(err)
	}

	client := NewClient(cfgA, idA, storeA)
	if err := client.SendTo(context.Background(), cfgA.Peers[0]); err != nil {
		t.Fatal(err)
	}
	<-done

	outgoing, err = storeA.Inspect(context.Background(), outgoing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if outgoing.Status != "completed" {
		t.Fatalf("sender status = %q, want completed", outgoing.Status)
	}
	incoming, err := storeB.ListQueue(context.Background(), "incoming", "completed")
	if err != nil {
		t.Fatal(err)
	}
	if len(incoming) != 1 {
		t.Fatalf("completed incoming transfers = %d, want 1", len(incoming))
	}
	archivedFiles, err := os.ReadDir(cfgB.Storage.Archive)
	if err != nil {
		t.Fatal(err)
	}
	if len(archivedFiles) != 1 {
		t.Fatalf("archived files = %d, want 1", len(archivedFiles))
	}
	archived, err := os.ReadFile(filepath.Join(cfgB.Storage.Archive, archivedFiles[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	if string(archived) != string(payload) {
		t.Fatalf("archived payload mismatch")
	}
}

func TestTransferIDValidation(t *testing.T) {
	valid := []string{
		"tr-0123456789abcdef0123456789abcdef",
		"tr-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
	for _, id := range valid {
		if err := validTransferID(id); err != nil {
			t.Fatalf("valid ID rejected: %s", id)
		}
	}
	invalid := []string{
		"",
		"../escape",
		"tr-../../outside",
		"anything",
		"tr-ABC",
	}
	for _, id := range invalid {
		if err := validTransferID(id); err == nil {
			t.Fatalf("invalid ID accepted: %q", id)
		}
	}
}
