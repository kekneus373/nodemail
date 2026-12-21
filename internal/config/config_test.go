package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	cfg := Default(filepath.Dir(path))
	cfg.Identity.NodeID = "nm1-test"
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Identity.NodeID != cfg.Identity.NodeID {
		t.Fatalf("node ID changed: got %q", loaded.Identity.NodeID)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("config permissions = %o, want 600", info.Mode().Perm())
	}
}

func TestListenAddressIsConfigurable(t *testing.T) {
	if Default("/tmp/nodemail").Listen != DefaultListenAddress {
		t.Fatalf("default listen = %q, want %q", Default("/tmp/nodemail").Listen, DefaultListenAddress)
	}

	path := filepath.Join(t.TempDir(), "config.yaml")
	cfg := Default(filepath.Dir(path))
	cfg.Listen = "127.0.0.1:3999"
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Listen != "127.0.0.1:3999" {
		t.Fatalf("configured listen = %q, want 127.0.0.1:3999", loaded.Listen)
	}
}
