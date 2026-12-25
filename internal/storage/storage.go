package storage

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

type Transfer struct {
	ID               string
	Direction        string
	PeerNodeID       string
	FileName         string
	StagedPath       string
	Size             int64
	Checksum         string
	Status           string
	Priority         int
	RetryCount       int
	NextAttemptAt    string
	LastError        string
	BytesTransferred int64
	CreatedAt        string
	UpdatedAt        string
}

type QueueStats struct {
	PendingOutgoing int
	PendingIncoming int
	UploadedBytes   int64
	DownloadedBytes int64
	InProgress      int
}

var ErrDuplicate = errors.New("duplicate transfer")

func Open(databasePath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(databasePath), 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", databasePath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	store := &Store{db: db}
	if err := store.migrate(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate(ctx context.Context) error {
	schema := `
CREATE TABLE IF NOT EXISTS metadata (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS transfer_history (
	id TEXT PRIMARY KEY,
	direction TEXT NOT NULL,
	node_id TEXT NOT NULL,
	file_name TEXT NOT NULL,
	size INTEGER NOT NULL,
	checksum TEXT,
	status TEXT NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_transfer_history_status ON transfer_history(status);

CREATE TABLE IF NOT EXISTS queue_entries (
	id TEXT PRIMARY KEY,
	direction TEXT NOT NULL,
	peer_node_id TEXT NOT NULL,
	file_name TEXT NOT NULL,
	staged_path TEXT NOT NULL,
	size INTEGER NOT NULL,
	checksum TEXT NOT NULL,
	status TEXT NOT NULL,
	priority INTEGER NOT NULL DEFAULT 50,
	retry_count INTEGER NOT NULL DEFAULT 0,
	next_attempt_at TEXT,
	last_error TEXT,
	bytes_transferred INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_queue_unique_delivery
	ON queue_entries(direction, peer_node_id, checksum);
CREATE INDEX IF NOT EXISTS idx_queue_status ON queue_entries(status);
CREATE INDEX IF NOT EXISTS idx_queue_direction ON queue_entries(direction);

CREATE TABLE IF NOT EXISTS transfer_events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	transfer_id TEXT NOT NULL,
	status TEXT NOT NULL,
	message TEXT,
	created_at TEXT NOT NULL,
	FOREIGN KEY(transfer_id) REFERENCES queue_entries(id)
);
`
	if _, err := s.db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `PRAGMA table_info(queue_entries)`)
	if err != nil {
		return err
	}
	hasBytesTransferred := false
	for rows.Next() {
		var cid int
		var name, columnType string
		var notNull, primaryKey int
		var defaultValue any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		if name == "bytes_transferred" {
			hasBytesTransferred = true
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if !hasBytesTransferred {
		if _, err := s.db.ExecContext(ctx, `ALTER TABLE queue_entries ADD COLUMN bytes_transferred INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SetMetadata(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO metadata(key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
		key, value)
	return err
}

func (s *Store) GetMetadata(ctx context.Context, key string) (string, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM metadata WHERE key = ?`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return value, err
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func newTransferID() (string, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return "tr-" + hex.EncodeToString(random), nil
}

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func (s *Store) RegisterOutgoing(ctx context.Context, peerNodeID, fileName, stagedPath string, size int64, checksum string, priority int) (*Transfer, error) {
	return s.register(ctx, "", "outgoing", peerNodeID, fileName, stagedPath, size, checksum, priority)
}

func (s *Store) RegisterIncoming(ctx context.Context, transferID, peerNodeID, fileName, stagedPath string, size int64, checksum string, priority int) (*Transfer, error) {
	return s.register(ctx, transferID, "incoming", peerNodeID, fileName, stagedPath, size, checksum, priority)
}

func (s *Store) register(ctx context.Context, transferID, direction, peerNodeID, fileName, stagedPath string, size int64, checksum string, priority int) (*Transfer, error) {
	if strings.TrimSpace(peerNodeID) == "" {
		return nil, fmt.Errorf("peer node ID is required")
	}
	if strings.TrimSpace(fileName) == "" {
		return nil, fmt.Errorf("file name is required")
	}
	if size < 0 {
		return nil, fmt.Errorf("file size cannot be negative")
	}
	if checksum == "" {
		return nil, fmt.Errorf("checksum is required")
	}
	if priority < 0 || priority > 100 {
		return nil, fmt.Errorf("priority must be between 0 and 100")
	}

	var existing Transfer
	err := s.db.QueryRowContext(ctx,
		`SELECT id, direction, peer_node_id, file_name, staged_path, size, checksum,
		        status, priority, retry_count, COALESCE(next_attempt_at,''), COALESCE(last_error,''),
		        created_at, updated_at
		   FROM queue_entries
		  WHERE direction=? AND peer_node_id=? AND checksum=?`,
		direction, peerNodeID, checksum).Scan(
		&existing.ID, &existing.Direction, &existing.PeerNodeID, &existing.FileName,
		&existing.StagedPath, &existing.Size, &existing.Checksum, &existing.Status,
		&existing.Priority, &existing.RetryCount, &existing.NextAttemptAt,
		&existing.LastError, &existing.CreatedAt, &existing.UpdatedAt)
	if err == nil {
		return nil, ErrDuplicate
	}
	if err != sql.ErrNoRows {
		return nil, err
	}

	if transferID == "" {
		var err error
		transferID, err = newTransferID()
		if err != nil {
			return nil, err
		}
	}
	createdAt := nowUTC()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx,
		`INSERT INTO queue_entries(
			id,direction,peer_node_id,file_name,staged_path,size,checksum,status,
			priority,retry_count,next_attempt_at,last_error,created_at,updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		transferID, direction, peerNodeID, fileName, stagedPath, size, checksum,
		"pending", priority, 0, nil, nil, createdAt, createdAt)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, ErrDuplicate
		}
		return nil, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO transfer_history(
			id,direction,node_id,file_name,size,checksum,status,created_at,updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?)`,
		transferID, direction, peerNodeID, fileName, size, checksum,
		"pending", createdAt, createdAt); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO transfer_events(transfer_id,status,message,created_at)
		 VALUES(?,?,?,?)`,
		transferID, "pending", "registered", createdAt); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return s.Inspect(ctx, transferID)
}

func (s *Store) UpdateTransferStatus(ctx context.Context, transferID, status, message string) error {
	validStatus := map[string]bool{
		"pending": true, "in_progress": true, "completed": true, "failed": true, "cancelled": true,
	}
	if !validStatus[status] {
		return fmt.Errorf("invalid transfer status %q", status)
	}
	updatedAt := nowUTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx,
		`UPDATE queue_entries SET status=?, last_error=?, updated_at=? WHERE id=?`,
		status, message, updatedAt, transferID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return sql.ErrNoRows
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE transfer_history SET status=?, updated_at=? WHERE id=?`,
		status, updatedAt, transferID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO transfer_events(transfer_id,status,message,created_at)
		 VALUES(?,?,?,?)`,
		transferID, status, message, updatedAt); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ScheduleRetry(ctx context.Context, transferID, message, nextAttemptAt string) error {
	updatedAt := nowUTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx,
		`UPDATE queue_entries
		    SET status='pending', retry_count=retry_count+1, next_attempt_at=?,
		        last_error=?, updated_at=?
		  WHERE id=?`,
		nextAttemptAt, message, updatedAt, transferID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return sql.ErrNoRows
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO transfer_events(transfer_id,status,message,created_at)
		 VALUES(?,?,?,?)`,
		transferID, "pending", message, updatedAt); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE transfer_history SET status='pending', updated_at=? WHERE id=?`,
		updatedAt, transferID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SetTransferOffset(ctx context.Context, transferID string, offset int64) error {
	updatedAt := nowUTC()
	result, err := s.db.ExecContext(ctx,
		`UPDATE queue_entries SET bytes_transferred=?, updated_at=? WHERE id=?`,
		offset, updatedAt, transferID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) TransferOffset(ctx context.Context, transferID string) (int64, error) {
	var offset int64
	err := s.db.QueryRowContext(ctx,
		`SELECT bytes_transferred FROM queue_entries WHERE id=?`, transferID).Scan(&offset)
	if err == sql.ErrNoRows {
		return 0, fmt.Errorf("transfer %q not found", transferID)
	}
	return offset, err
}

func (s *Store) RecoverInterruptedTransfers(ctx context.Context) (int, error) {
	updatedAt := nowUTC()
	result, err := s.db.ExecContext(ctx,
		`UPDATE queue_entries SET status='pending', last_error='recovered after restart',
		    next_attempt_at=NULL, updated_at=? WHERE status='in_progress'`,
		updatedAt)
	if err != nil {
		return 0, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if affected > 0 {
		if _, err := s.db.ExecContext(ctx,
			`UPDATE transfer_history SET status='pending', updated_at=? WHERE status='in_progress'`,
			updatedAt); err != nil {
			return 0, err
		}
	}
	return int(affected), nil
}

func (s *Store) PurgeTransfers(ctx context.Context) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM queue_entries`).Scan(&count); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM transfer_events`); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM queue_entries`); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM transfer_history`); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) Backup(ctx context.Context, destination string) error {
	if err := s.db.PingContext(ctx); err != nil {
		return err
	}
	sourcePath := ""
	var seq int
	var name string
	if err := s.db.QueryRowContext(ctx, `PRAGMA database_list`).Scan(&seq, &name, &sourcePath); err != nil {
		return err
	}
	source, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer source.Close()
	if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(destination), ".backup-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := io.Copy(tmp, source); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, destination); err != nil {
		return err
	}
	return nil
}

func scanTransfer(row interface {
	Scan(dest ...any) error
}) (*Transfer, error) {
	var transfer Transfer
	err := row.Scan(
		&transfer.ID, &transfer.Direction, &transfer.PeerNodeID, &transfer.FileName,
		&transfer.StagedPath, &transfer.Size, &transfer.Checksum, &transfer.Status,
		&transfer.Priority, &transfer.RetryCount, &transfer.NextAttemptAt,
		&transfer.LastError, &transfer.CreatedAt, &transfer.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &transfer, nil
}

func (s *Store) Inspect(ctx context.Context, transferID string) (*Transfer, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id,direction,peer_node_id,file_name,staged_path,size,checksum,status,
		        priority,retry_count,COALESCE(next_attempt_at,''),COALESCE(last_error,''),
		        created_at,updated_at
		   FROM queue_entries WHERE id=?`,
		transferID)
	transfer, err := scanTransfer(row)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("transfer %q not found", transferID)
	}
	return transfer, err
}

func (s *Store) ListQueue(ctx context.Context, direction, status string) ([]Transfer, error) {
	query := `SELECT id,direction,peer_node_id,file_name,staged_path,size,checksum,status,
	                 priority,retry_count,COALESCE(next_attempt_at,''),COALESCE(last_error,''),
	                 created_at,updated_at
	            FROM queue_entries WHERE 1=1`
	args := []any{}
	if direction != "" && direction != "all" {
		query += " AND direction=?"
		args = append(args, direction)
	}
	if status != "" && status != "all" {
		query += " AND status=?"
		args = append(args, status)
	}
	query += " ORDER BY priority DESC, created_at ASC"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	transfers := []Transfer{}
	for rows.Next() {
		var transfer Transfer
		if err := rows.Scan(
			&transfer.ID, &transfer.Direction, &transfer.PeerNodeID, &transfer.FileName,
			&transfer.StagedPath, &transfer.Size, &transfer.Checksum, &transfer.Status,
			&transfer.Priority, &transfer.RetryCount, &transfer.NextAttemptAt,
			&transfer.LastError, &transfer.CreatedAt, &transfer.UpdatedAt); err != nil {
			return nil, err
		}
		transfers = append(transfers, transfer)
	}
	return transfers, rows.Err()
}

func (s *Store) QueueStats(ctx context.Context) (QueueStats, error) {
	var stats QueueStats
	rows := [][2]any{}
	_ = rows
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM queue_entries WHERE direction='outgoing' AND status='pending'`).Scan(&stats.PendingOutgoing); err != nil {
		return stats, err
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM queue_entries WHERE direction='incoming' AND status='pending'`).Scan(&stats.PendingIncoming); err != nil {
		return stats, err
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM queue_entries WHERE status='in_progress'`).Scan(&stats.InProgress); err != nil {
		return stats, err
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(bytes_transferred),0) FROM queue_entries WHERE direction='outgoing'`).Scan(&stats.UploadedBytes); err != nil {
		return stats, err
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(bytes_transferred),0) FROM queue_entries WHERE direction='incoming'`).Scan(&stats.DownloadedBytes); err != nil {
		return stats, err
	}
	return stats, nil
}
