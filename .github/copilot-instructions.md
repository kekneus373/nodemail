### Development environment: NixOS (mandatory)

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