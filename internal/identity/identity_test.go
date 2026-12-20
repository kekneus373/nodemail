package identity

import (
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
