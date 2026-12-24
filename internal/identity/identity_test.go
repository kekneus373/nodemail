package identity

import (
	"crypto/ed25519"
	"crypto/x509"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity", "node.key")
	created, err := Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(created.NodeID, "nm1-") {
		t.Fatalf("unexpected node ID: %q", created.NodeID)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.NodeID != created.NodeID {
		t.Fatalf("node ID changed: got %q, want %q", loaded.NodeID, created.NodeID)
	}
}

func TestTLSCertificate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity", "node.key")
	id, err := Create(path)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := id.TLSCertificate()
	if err != nil {
		t.Fatal(err)
	}
	if certificate.Leaf == nil {
		t.Fatal("TLS certificate leaf is not parsed")
	}
	cert, err := x509.ParseCertificate(certificate.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	publicKey, ok := cert.PublicKey.(ed25519.PublicKey)
	if !ok {
		t.Fatal("certificate does not contain an Ed25519 public key")
	}
	derivedNodeID, err := NodeIDForPublicKey(publicKey)
	if err != nil {
		t.Fatal(err)
	}
	if derivedNodeID != id.NodeID {
		t.Fatalf("certificate node ID mismatch: got %q, want %q", cert.Subject.CommonName, id.NodeID)
	}
}
