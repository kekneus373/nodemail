# NodeMail

NodeMail is a reliable asynchronous file transfer agent for independent nodes.
Milestone 1 provides node initialization, persistent configuration, SQLite metadata,
filesystem spool directories, structured logging, and an Ed25519 node identity.
Milestone 2 adds a persistent outgoing/incoming queue, transfer lifecycle state,
SHA-256 metadata, retry state, transfer history, and duplicate-safe registration.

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

The default configuration is `~/.nodemail/config.yaml`. Use `--config` or
`NODEMAIL_CONFIG` to select another node state directory.
