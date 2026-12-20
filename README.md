# NodeMail

NodeMail is a reliable asynchronous file transfer agent for independent nodes.
Milestone 1 provides node initialization, persistent configuration, SQLite metadata,
filesystem spool directories, structured logging, and an Ed25519 node identity.
Milestone 2 adds a persistent outgoing/incoming queue, transfer lifecycle state,
SHA-256 metadata, retry state, transfer history, and duplicate-safe registration.
Milestone 3 adds a framed TCP protocol, mutually authenticated TLS 1.3 sessions,
peer authorization, queue synchronization, chunked payload transfer, checksum
verification, and atomic receipt archival.
Milestone 4 persists transfer byte offsets, resumes at the receiver's acknowledged
position, retries interrupted transfers with configurable delays, and records
retry state across process restarts. Repeated chunks are acknowledged without
duplicating receiver data.

## Build

NodeMail requires Go 1.23 or newer. This project follows the repository's classic
Nix shell environment:

```sh
nix-shell -p go --run 'go build ./...'
```

## Initialize a node

```sh
nix-shell -p go --run 'go run ./cmd/nodemail init'
nix-shell -p go --run 'go run ./cmd/nodemail status'
nix-shell -p go --run 'go run ./cmd/nodemail node list'
```

Register an offline outgoing transfer:

```sh
nix-shell -p go --run 'go run ./cmd/nodemail send --to nm1-peer /path/to/file'
nix-shell -p go --run 'go run ./cmd/nodemail queue --direction outgoing'
nix-shell -p go --run 'go run ./cmd/nodemail transfer list'
nix-shell -p go --run 'go run ./cmd/nodemail transfer inspect <transfer-id>'
```

Register and connect independently running nodes:

```sh
nix-shell -p go --run 'go run ./cmd/nodemail start'
nix-shell -p go --run 'go run ./cmd/nodemail node add nm1-peer --address 127.0.0.1:2777 --public-key <base64-ed25519-key>'
nix-shell -p go --run 'go run ./cmd/nodemail poll --to nm1-peer'
```

The peer public key is stored in the initialized configuration under
`identity.public_key`.

Reliability defaults can be configured in `config.yaml`:

```yaml
reliability:
  max_retries: 10
  retry_delay_seconds: 30
  chunk_size: 1048576
```

Milestone 5 runs the listener and peer scheduler unattended:

```sh
nix-shell -p go --run 'go run ./cmd/nodemail start'
```

Configure automatic polling in `config.yaml`:

```yaml
scheduler:
  poll_interval_seconds: 60
  poll_immediately: true
  max_concurrent_peers: 4
```

The daemon polls every registered peer concurrently up to the configured limit,
recovers interrupted transfers at startup, and shuts down on SIGINT or SIGTERM.

## Terminal dashboard

```sh
nodemail live
```

The dashboard shows node/listener state, UP/DL byte totals, queue counts,
in-progress transfers, queue entries, and next scheduled poll time.

## Backup

```sh
nodemail backup --destination /secure/backups/nodemail-2026
```

Deployment and recovery procedures are documented in
[DEPLOYMENT.md](/home/wynz/CodeProjectsHP/nodemail/docs/DEPLOYMENT.md) and
[BACKUP_RECOVERY.md](/home/wynz/CodeProjectsHP/nodemail/docs/BACKUP_RECOVERY.md).

The default configuration is `~/.nodemail/config.yaml`. Use `--config` or
`NODEMAIL_CONFIG` to select another node state directory.
