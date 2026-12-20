package storage

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAndMetadata(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(filepath.Join(dir, "data", "nodemail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	ctx := context.Background()
	if err := store.SetMetadata(ctx, "node_id", "nm1-test"); err != nil {
		t.Fatal(err)
	}
	value, err := store.GetMetadata(ctx, "node_id")
	if err != nil {
		t.Fatal(err)
	}
	if value != "nm1-test" {
		t.Fatalf("got %q, want nm1-test", value)
	}
}

func TestStageFileChecksum(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "payload.bin")
	if err := os.WriteFile(source, []byte("nodemail"), 0o600); err != nil {
		t.Fatal(err)
	}
	destinationDir := filepath.Join(dir, "spool")
	if err := EnsureDirectories(destinationDir); err != nil {
		t.Fatal(err)
	}
	destination, checksum, size, err := StageFile(source, destinationDir)
	if err != nil {
		t.Fatal(err)
	}
	if size != 8 {
		t.Fatalf("size = %d, want 8", size)
	}
	if len(checksum) != 64 {
		t.Fatalf("unexpected checksum length: %d", len(checksum))
	}
	if _, err := os.Stat(destination); err != nil {
		t.Fatalf("staged file missing: %v", err)
	}
}
