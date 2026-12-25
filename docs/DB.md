# Database role

NodeMail uses SQLite as its **durable metadata and queue database**, not to store file payloads.

- Default database location: `~/.nodemail/data/nodemail.db`
- Configured by `storage.database` in `config.go`
- Opened through `storage.Open(...)` in `storage.go`
- Uses the Go SQLite driver `modernc.org/sqlite`
- Limits the pool to one open connection, simplifying consistent access

The database is the source of truth for transfer state. Actual payload bytes are stored on the filesystem in the spool and archive directories.

## Tables

SQLite schema creation is in `storage.go`:

- `metadata`
  - Stores node-level key/value settings
  - Currently used for the node ID during initialization
- `queue_entries`
  - Current outgoing and incoming queue
  - Contains peer, filename, staged path, size, checksum, status, priority, retry count, next attempt, and byte offset
- `transfer_history`
  - Stable record of a transfer's lifecycle
- `transfer_events`
  - Append-style status audit trail for each transfer
- Indexes
  - Speed status/direction queries
  - Prevent duplicate delivery using `(direction, peer_node_id, checksum)`

The duplicate key ensures that resubmitting the same file to the same peer is rejected, although incoming duplicates can be handled as resumption or already-completed transfers.

## Queue lifecycle

When `nodemail send` stages a file:

1. The payload is copied to the spool.
2. A SHA-256 checksum and file size are calculated.
3. The transfer is registered in SQLite as `pending`.

This flow is implemented in `cli.go` and `spool.go`.

Valid transfer statuses are:

- `pending`
- `in_progress`
- `completed`
- `failed`
- `cancelled`

Status changes update both the queue entry and transfer history, and create an event. This is performed atomically using a SQL transaction in `storage.go`.

## Transfer and recovery data

The database persists:

- **Transfer ID**: Binds offers and chunks to one transfer.
- **Checksum**: Used to verify a completed payload.
- **Byte offset**: Allows an interrupted transfer to resume.
- **Retry count**: Tracks retry exhaustion.
- **Next attempt**: Prevents premature retry attempts.
- **Last error**: Records the latest transfer failure.

The outgoing client reads pending transfers from SQLite and schedules retries in `session.go`. Byte offsets are updated after acknowledgments in `session.go`.

At startup, `in_progress` transfers are changed to `pending` in `storage.go`. The CLI invokes this recovery before starting the daemon in `cli.go`.

## Incoming transfers

For each received offer, the receiver records an incoming queue entry with the sender-provided transfer ID, size, and checksum in `session.go`.

Received chunks are staged under `spool/incoming/*.part`, and offsets are persisted after each successful write. Once the complete size is received, NodeMail:

1. Verifies the exact byte size.
2. Calculates the SHA-256 checksum.
3. Atomically moves the staged file into the archive.
4. Marks the transfer `completed`.

That verification and completion process is in `session.go`.

## Database and filesystem coordination

SQLite metadata and filesystem payloads must be backed up together.

The database tracks **what should exist** and **where it is**, while:

- The spool stores staged outgoing and incoming data.
- The archive stores verified incoming files.
- Checksums and offsets connect database state to filesystem state.

For recovery, the database, identity, spool, archive, and configuration should be restored together; transfer state then reconciles with the staged payload files. Backup and recovery behavior is documented in `BACKUP_RECOVERY.md`.

## Purging transfer indexes

Stop the daemon and run:

```sh
nodemail db purge --force
```

The purge is atomic and removes all rows from `queue_entries`,
`transfer_history`, and `transfer_events`. The `metadata` table, configuration,
identity, peers, spool, and archive are not changed.

This command removes transfer records only. It does not delete or reconcile
payload files on the filesystem, so stale spool or archive files may remain.
Use it only for debugging or recovery after preserving a backup.