package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestListSpoolFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "b.bin"), []byte("b"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("aa"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".stage-partial"), []byte("tmp"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "directory"), 0o700); err != nil {
		t.Fatal(err)
	}

	files, err := ListSpoolFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("spool file count = %d, want 2", len(files))
	}
	if files[0].Name != "a.txt" || files[1].Name != "b.bin" {
		t.Fatalf("spool files = %#v", files)
	}
}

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

func TestOutgoingQueueDuplicateAndLifecycle(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(filepath.Join(dir, "data", "nodemail.db"))
	if err != nil {
		t.Fatal(err)
	}

	transfer, err := store.RegisterOutgoing(context.Background(), "nm1-peer", "payload.bin", "/spool/payload", 8, "abc123", 50)
	if err != nil {
		t.Fatal(err)
	}
	if transfer.Status != "pending" {
		t.Fatalf("status = %q, want pending", transfer.Status)
	}
	if _, err := store.RegisterOutgoing(context.Background(), "nm1-peer", "payload.bin", "/spool/payload", 8, "abc123", 50); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("got duplicate error %v", err)
	}
	if err := store.UpdateTransferStatus(context.Background(), transfer.ID, "in_progress", ""); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateTransferStatus(context.Background(), transfer.ID, "completed", ""); err != nil {
		t.Fatal(err)
	}

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = Open(filepath.Join(dir, "data", "nodemail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	reloaded, err := store.Inspect(context.Background(), transfer.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Status != "completed" {
		t.Fatalf("status after reopen = %q, want completed", reloaded.Status)
	}
	queue, err := store.ListQueue(context.Background(), "outgoing", "all")
	if err != nil {
		t.Fatal(err)
	}
	if len(queue) != 1 {
		t.Fatalf("queue length = %d, want 1", len(queue))
	}
}

func TestIncomingQueueAndRetry(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "nodemail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	ctx := context.Background()
	transfer, err := store.RegisterIncoming(ctx, "tr-incoming-1", "nm1-peer", "incoming.bin", "/spool/incoming", 42, "def456", 60)
	if err != nil {
		t.Fatal(err)
	}
	if transfer.Direction != "incoming" {
		t.Fatalf("direction = %q, want incoming", transfer.Direction)
	}
	if err := store.ScheduleRetry(ctx, transfer.ID, "temporary read failure", "2030-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	reloaded, err := store.Inspect(ctx, transfer.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.RetryCount != 1 || reloaded.Status != "pending" {
		t.Fatalf("unexpected retry state: status=%q retries=%d", reloaded.Status, reloaded.RetryCount)
	}
	if reloaded.NextAttemptAt != "2030-01-01T00:00:00Z" {
		t.Fatalf("next attempt = %q", reloaded.NextAttemptAt)
	}
}

func TestTransferOffsetPersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nodemail.db")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	transfer, err := store.RegisterOutgoing(context.Background(), "nm1-peer", "large.bin", "/spool/large", 4096, "offset123", 50)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetTransferOffset(context.Background(), transfer.ID, 2048); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	offset, err := store.TransferOffset(context.Background(), transfer.ID)
	if err != nil {
		t.Fatal(err)
	}
	if offset != 2048 {
		t.Fatalf("offset = %d, want 2048", offset)
	}
}

func TestRecoverInterruptedTransfers(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "nodemail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	ctx := context.Background()
	transfer, err := store.RegisterOutgoing(ctx, "nm1-peer", "large.bin", "/spool/large", 4096, "recovery123", 50)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateTransferStatus(ctx, transfer.ID, "in_progress", ""); err != nil {
		t.Fatal(err)
	}
	recovered, err := store.RecoverInterruptedTransfers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if recovered != 1 {
		t.Fatalf("recovered = %d, want 1", recovered)
	}
	reloaded, err := store.Inspect(ctx, transfer.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Status != "pending" {
		t.Fatalf("status = %q, want pending", reloaded.Status)
	}
}

func TestBackupCreatesDatabaseCopy(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(filepath.Join(dir, "nodemail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.SetMetadata(context.Background(), "backup", "test"); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(dir, "backup", "nodemail.db")
	if err := store.Backup(context.Background(), destination); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(destination)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Fatal("backup database is empty")
	}
}

func TestPurgeTransfersPreservesMetadata(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "nodemail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	ctx := context.Background()
	if err := store.SetMetadata(ctx, "node_id", "nm1-test"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RegisterOutgoing(ctx, "nm1-peer", "payload.bin", "/spool/payload", 8, "purge123", 50); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RegisterIncoming(ctx, "tr-incoming-purge", "nm1-peer", "incoming.bin", "/spool/incoming", 16, "purge456", 50); err != nil {
		t.Fatal(err)
	}

	purged, err := store.PurgeTransfers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if purged != 2 {
		t.Fatalf("purged = %d, want 2", purged)
	}

	queue, err := store.ListQueue(ctx, "all", "all")
	if err != nil {
		t.Fatal(err)
	}
	if len(queue) != 0 {
		t.Fatalf("queue length after purge = %d, want 0", len(queue))
	}

	var historyCount, eventCount int
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transfer_history`).Scan(&historyCount); err != nil {
		t.Fatal(err)
	}
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transfer_events`).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if historyCount != 0 || eventCount != 0 {
		t.Fatalf("remaining history/events = %d/%d, want 0/0", historyCount, eventCount)
	}

	nodeID, err := store.GetMetadata(ctx, "node_id")
	if err != nil {
		t.Fatal(err)
	}
	if nodeID != "nm1-test" {
		t.Fatalf("node ID after purge = %q, want nm1-test", nodeID)
	}
}

func TestConcurrentQueueRegistration(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "nodemail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			_, err := store.RegisterOutgoing(
				context.Background(),
				"nm1-peer",
				"file-"+fmt.Sprintf("%d", index)+".bin",
				"/spool/file",
				1,
				fmt.Sprintf("%064d", index),
				50,
			)
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	queue, err := store.ListQueue(context.Background(), "outgoing", "all")
	if err != nil {
		t.Fatal(err)
	}
	if len(queue) != 20 {
		t.Fatalf("queue length = %d, want 20", len(queue))
	}
}
