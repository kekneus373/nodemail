package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"nodemail/internal/config"
	"nodemail/internal/storage"
)

func TestKeyBindingsAndSpoolRefresh(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default(dir)
	cfg.Storage.Spool = filepath.Join(dir, "spool")
	if err := storage.EnsureDirectories(cfg.Storage.Spool); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.Storage.Spool, "payload.bin"), []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := storage.Open(filepath.Join(dir, "nodemail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	model := New(cfg, store, "nm1-test")
	updated, _ := model.Update(refreshMsg{})
	model = updated.(Model)
	if len(model.spool) != 1 {
		t.Fatalf("spool files = %d, want 1", len(model.spool))
	}
	if !strings.Contains(model.View(), "Spool: 1 file") ||
		!strings.Contains(model.View(), "Unregistered: 1") {
		t.Fatalf("view does not show spool file count:\n%s", model.View())
	}

	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	model = updated.(Model)
	if !model.showHelp {
		t.Fatal("help key did not toggle help")
	}
}
