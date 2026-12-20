# NodeMail

NodeMail is a reliable asynchronous file transfer agent for independent nodes.
Milestone 1 provides node initialization, persistent configuration, SQLite metadata,
filesystem spool directories, structured logging, and an Ed25519 node identity.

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

The default configuration is `~/.nodemail/config.yaml`. Use `--config` or
`NODEMAIL_CONFIG` to select another node state directory.
