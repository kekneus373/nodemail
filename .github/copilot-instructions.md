# NodeMail agent instructions

These instructions apply to all code and documentation changes in this repository.
The project brief is in [prompt.md](prompt.md). Read it before starting work, and
preserve its store-and-forward philosophy throughout the implementation.

## Mission

NodeMail is a reliable, autonomous, peer-to-peer, asynchronous file transfer
agent. It is not a FidoNet/FTN implementation and must not inherit historical
protocol, addressing, or compatibility requirements unless they are independently
required by this project.

Optimize for:

- persistent queues and resumable transfers
- unattended operation and crash recovery
- explicit, atomic state transitions
- duplicate-safe delivery and checksum verification
- mutual authentication and least privilege
- small, documented interfaces
- Linux and Windows portability

Avoid centralized infrastructure, mandatory cloud services, external databases,
microservices, Kubernetes, web dashboards in the MVP, and unrelated features.

## Technology and layout

- Primary language: Go.
- Networking: Go standard library.
- Metadata: SQLite.
- Payload storage: local filesystem spools and archives.
- Identity: Ed25519.
- Transport security: mutually authenticated TLS 1.3.
- Configuration: YAML.
- CLI: Cobra.
- TUI: Bubble Tea.
- Logging: structured logging.
- Tests: Go testing.

Follow the existing package boundaries under `internal/`:

- `internal/identity`: node identity and key handling
- `internal/config`: configuration loading and validation
- `internal/storage`: SQLite and filesystem state
- `internal/protocol`: wire framing and protocol messages
- `internal/session`: peer sessions and authentication
- `internal/transport`: listeners and outgoing connections
- `internal/scheduler`: polling and retry automation
- `internal/tui`: terminal dashboard
- `internal/cli`: command-line behavior

Do not move behavior across modules merely for convenience. Prefer interfaces
that permit isolated unit tests and independently running integration nodes.

## Milestone discipline

The milestones in `prompt.md` are sequential:

1. Project foundation
2. Queue management
3. Two-node communication
4. Reliability
5. Automation
6. Production readiness

Complete only the milestone or scope requested by the user. Do not implement later
milestones, historical compatibility, or optional features opportunistically.
If necessary functionality is discovered inside the current milestone, explain
the architectural decision and keep it as small as possible.

For each implementation milestone:

1. Inspect existing code and tests.
2. Explain the implementation approach and key decisions.
3. Make the smallest coherent code changes.
4. Add or update focused automated tests.
5. Run the smallest relevant test command, then the full suite.
6. Update directly related documentation.
7. Report what changed, what was validated, and any remaining risk.

## Reliability rules

Reliability is more important than feature count.

- Persist queue, transfer, retry, acknowledgment, and offset state durably.
- Treat crashes and partial writes as normal operating conditions.
- Use at-least-once transmission with idempotent processing.
- Provide exactly-once logical delivery within the receiving node's durable store;
  never claim exactly-once network delivery.
- Every file must have a transfer ID and cryptographic checksum.
- Resume transfers by persisted byte offsets.
- Stage received payloads before checksum verification and atomic installation.
- Prevent duplicate transfer completion and archive entries.
- Recover interrupted transfers and retries during startup.
- Use atomic filesystem operations and durable metadata updates.
- Avoid state transitions that mark a transfer complete before its payload is
  verified and durably recorded.
- Make retry policy configurable and bounded.
- Ensure shutdown, listener, scheduler, and session goroutines terminate cleanly.

If SQLite and filesystem state can diverge, design the recovery journal and startup
repair behavior explicitly. Do not silently discard or overwrite pending state.

## Protocol rules

The protocol is NodeMail-specific, versioned, and intentionally small. It must support
node identification, mutual authentication, session negotiation, queue
synchronization, transfer metadata, chunk exchange, acknowledgments, resumability,
integrity verification, error reporting, and graceful disconnect.

- Define message types and framing explicitly.
- Validate sizes and limits before allocation or storage.
- Include protocol versions and reject incompatible sessions clearly.
- Verify peer identity and authorization before any transfer data is exchanged.
- Bind transfer metadata and chunks to a unique transfer ID.
- Include the checksum and exact payload size in durable metadata.
- Use error states and logs that do not expose credentials or private keys.

Do not add unnecessary protocol modes or legacy compatibility.

## Security rules

- Require TLS 1.3 mutual authentication.
- Use explicit peer authorization; unknown or unregistered peers are rejected.
- Keep private keys and credentials outside source control.
- Treat all configuration and received metadata as untrusted.
- Protect against path traversal, absolute and escaping paths, symlinks, and
  unsafe rename/replace operations.
- Enforce file size, chunk size, connection, timeout, retry, and concurrency limits.
- Stage and verify received files before moving them into their destination.
- Never execute received files or interpret them as commands.
- Write audit-relevant events and structured operational errors.
- Avoid logging secrets, private keys, public-key material from untrusted input,
  or full file contents.

## CLI and TUI rules

- Maintain `nodemail init`, `status`, `node`, `send`, `queue`, `transfer`, `start`,
  `poll`, `live`, `logs`, `stop`, and `backup` behavior unless changing scope
  requires a documented correction.
- Preserve existing command names and flag conventions.
- Use explicit exit codes and actionable errors.
- Keep the TUI read-only unless a requested milestone explicitly requires control.
- The TUI and live status must not be a second source of truth; derive state from
  SQLite and runtime managers.
- Dashboard refresh and navigation must remain responsive under queue growth.

Use the T-Mail keybindings in `.github/t-mail.hlp` as inspiration for NodeMail
keybindings where they remain practical for the modern TUI, but do not reproduce
the legacy protocol or workflow.

## Testing and validation

All behavioral changes require focused tests.

- Use table-driven unit tests for parsing, validation, and state transitions.
- Test success and failure paths, restarts, partial writes, duplicate delivery,
  stale offsets, retry exhaustion, and checksum mismatch.
- Test listener and outgoing-session behavior independently or with loopback nodes.
- Add integration coverage for two independently running nodes when network or
  protocol behavior changes.
- Run interrupted-transfer, crash-recovery, and repeated-delivery scenarios before
  considering reliability work complete.
- Run cross-platform builds for Linux and Windows for release changes.

Commands:

```sh
nix-shell -p go --run 'go test ./...'
nix-shell -p go --run 'go vet ./...'
nix-shell -p go gopls --run 'gofmt -w .'
```

Use the Makefile targets for reproducible package builds:

```sh
nix-shell -p gnumake --run 'make test'
nix-shell -p gnumake --run 'make build'
nix-shell -p gnumake --run 'make build-linux'
nix-shell -p gnumake --run 'make build-windows'
```

Do not assume global Go tools are installed. Invoke required development tools
through `nix-shell`.

## Documentation

Update `README.md` for user-visible behavior and the relevant files under `docs/`
for operational behavior. Document protocol state and wire behavior alongside
the implementation, not only in a design document.

Documentation must remain factual. Never describe tests or acceptance criteria as
passing unless they were actually run. Record migration and recovery implications
when storage or protocol formats change.

## Development environment: NixOS (mandatory)

The development machine runs NixOS and uses classic, non-flake Nix commands.

**Do not use Nix flakes.** Do not create `flake.nix`, `flake.lock`, `shell.nix`, or direnv configuration. Do not require `nix develop`.

Invoke development tools through `nix-shell` whenever needed:

- Non-interactive commands: `nix-shell -p <packages> --run '<command>'`
- Interactive shell: `nix-shell -p <packages> --command 'bash'`

Examples:

```bash
nix-shell -p go --run 'go build ./...'
nix-shell -p go --run 'go test ./...'
nix-shell -p go --run 'gofmt -w .'
nix-shell -p go gopls golangci-lint --run 'golangci-lint run'
```

The agent must invoke `nix-shell` itself for build and development-tool commands. Do not assume packages are globally installed or that a previously activated development shell exists.

Nix caches fetched packages and dependencies in `/nix/store`. Repeated invocations should reuse the local store rather than introducing a separate dependency-management mechanism.

Never use `apt`, `dnf`, `yum`, `pacman`, Homebrew, or manual system-wide installation instructions.

Keep commands reproducible and package requirements explicit. Add a package to the `nix-shell -p` invocation only when the task requires it.

All project code must remain portable and must not depend on NixOS-specific runtime paths or assumptions. NixOS is the development environment, not a runtime dependency.

## Development environment: Windows (optional)

Use native-installed Go and Git for Windows. Do not use WSL or Cygwin. Use the same `go` commands as on NixOS, but do not invoke `nix-shell`. Use the Makefile targets for reproducible builds.

Examples:

```powershell
go build ./...
go test ./...
gofmt -w .
golangci-lint run
```