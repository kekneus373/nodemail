# GitHub Copilot — PROJECT: NodeMail Master Instructions

### Modern asynchronous file transfer agent
*Inspired by the operating philosophy of historical [T-Mail](https://ru.wikipedia.org/wiki/T-Mail) by Andy Elkin.*

## CATEGORY 1 — PROJECT PHILOSOPHY, ARCHITECTURE, SOFTWARE CHOICES AND GUIDELINES

### 1. Project objective

Build a reliable, autonomous, asynchronous file transfer agent.

NodeMail enables independent computers and servers to exchange files without requiring both endpoints to be online simultaneously.

Its fundamental operating principle is:

**Persistent queues + automated connections + reliable delivery + unattended operation.**

The project takes inspiration from T-Mail's store-and-forward philosophy but does NOT implement FidoNet or FTN compatibility.

Do not implement historical protocols, addressing systems or legacy features unless they independently serve a documented modern requirement.

### 2. Core principles

- Independent nodes.
- Peer-to-peer communication.
- Persistent outgoing and incoming queues.
- Asynchronous file delivery.
- Automatic connection establishment.
- Configurable transfer schedules.
- Interrupted transfer recovery.
- Data integrity verification.
- Duplicate prevention.
- Unattended operation.
- No mandatory centralized infrastructure.
- Minimal operational complexity.

A node must remain fully functional without cloud services or permanent Internet connectivity.

### 3. Architecture

Implement a modular application with the following components.

**Node Manager**
- Unique node identity.
- Peer registry.
- Connection endpoints.
- Authentication credentials.
- Peer configuration.
- Connection policies.

**Queue Manager**
- Persistent outgoing queue.
- Incoming queue.
- Transfer priorities.
- Retry management.
- Duplicate detection.
- Transfer lifecycle management.

**Transfer Engine**
- Chunked file transmission.
- Transfer resumption.
- Integrity verification.
- Persistent acknowledgments.
- Interrupted session recovery.
- Concurrent transfer management.

**Session Manager**
- Peer connection establishment.
- Authentication.
- Protocol negotiation.
- Session lifecycle.
- Connection timeout management.
- Graceful termination.

**Scheduler**
- Automatic polling.
- Configurable schedules.
- Background queue processing.
- Retry scheduling.
- Unattended operation.

**Storage Manager**
- SQLite metadata.
- Filesystem-based payload storage.
- Transfer journal.
- Persistent queue state.
- Completed transfer archive.
- Crash recovery.

**Transport Manager**
- Direct TCP/IP initially.
- Transport abstraction.
- Optional relay support in future versions.
- Offline bundle import/export as a future extension.

### 4. Technology choices

Preferred stack:

| Component | Technology |
|---|---|
| Main language | Go |
| Networking | Go standard library |
| Metadata | SQLite |
| File storage | Local filesystem |
| Transfer security | TLS 1.3 |
| Compression | Zstandard, optional |
| Configuration | YAML |
| CLI | Cobra |
| Terminal UI | Bubble Tea |
| Logging | Structured logging |
| Testing | Go testing |
| Packaging | Standalone binaries |

Target Linux and Windows initially. Keep macOS compatibility in mind.

Avoid unnecessary microservices, Kubernetes, external databases and mandatory cloud dependencies.

### 5. Transfer protocol

Design a small, documented, versioned protocol specifically for NodeMail.

It must support:

- Node identification.
- Mutual authentication.
- Session negotiation.
- Queue synchronization.
- Transfer metadata exchange.
- File chunk transmission.
- Acknowledgments.
- Transfer resumption.
- Integrity verification.
- Error reporting.
- Graceful disconnection.

Use secure modern transport.

Every file must have a cryptographic checksum.

Every transfer must have a unique identifier.

Transfers must be resumable after network failures and application restarts.

Do not invent unnecessary protocol complexity.

### 6. Reliability requirements

This is the most important aspect of the project.

Guarantee:

- Persistent transfer state.
- Safe application restarts.
- Interrupted transfer recovery.
- Duplicate-safe delivery.
- Atomic filesystem operations.
- Checksum verification.
- Configurable retry policies.
- No premature transfer completion.
- No silent loss of acknowledged data.

Use at-least-once transmission with idempotent processing and exactly-once logical delivery within the receiving node's durable transfer store.

Do not claim exactly-once network delivery.

### 7. Security

Implement:

- TLS 1.3.
- Mutual node authentication.
- Secure credential storage.
- Explicit peer authorization.
- Safe filesystem operations.
- Path traversal protection.
- File size limits.
- Resource limits.
- Audit logging.

Never execute received files.

Received files must be staged, verified and atomically moved into their destination.

### 8. CLI and configuration

Provide a practical command-line and terminal interface.

Suggested commands:

- `nodemail live`
  - Dashboard containing session status, UP/DL stats, queue, transfer progress and more (something similar to [T-Mail's TUI](.github/images.png))
- `nodemail init`
- `nodemail start`
- `nodemail stop`
- `nodemail status`
- `nodemail node add`
- `nodemail node list`
- `nodemail send`
- `nodemail queue`
- `nodemail transfer list`
- `nodemail transfer inspect`
- `nodemail logs`

Support YAML configuration.

A web dashboard is optional and should not be part of the initial MVP.

### 9. Engineering guidelines

- Keep modules independently testable.
- Prefer simple and explicit interfaces.
- Avoid unnecessary abstractions.
- Document protocol behavior.
- Use structured logging.
- Handle errors explicitly.
- Make state transitions atomic.
- Include unit and integration tests.
- Test with independently running nodes.
- Maintain clear versioning.
- Prioritize reliability over feature count.

---

## CATEGORY 2 — CONCISE DEVELOPMENT MILESTONES

Implement sequentially. Do not skip milestones.

### MILESTONE 1 — Project foundation

- Initialize Go project.
- Establish project structure.
- Implement configuration.
- Implement logging.
- Implement SQLite storage.
- Implement filesystem spool.
- Implement CLI.
- Implement node identity.

**Deliverable:** Functional single-node application.

### MILESTONE 2 — Queue management

- Implement outgoing queue.
- Implement incoming queue.
- Implement file registration.
- Implement transfer metadata.
- Implement persistent queue state.
- Implement transfer history.
- Implement duplicate detection.

**Deliverable:** Fully functional offline transfer queue.

### MILESTONE 3 — Two-node communication

- Implement TCP listener.
- Implement outgoing connections.
- Implement peer authentication.
- Implement session negotiation.
- Implement protocol framing.
- Implement queue synchronization.
- Implement basic file transfers.

**Deliverable:** Two independent nodes exchanging files.

### MILESTONE 4 — Reliability

- Implement chunked transfers.
- Implement transfer resumption.
- Implement acknowledgments.
- Implement checksums.
- Implement retries.
- Implement duplicate-safe processing.
- Implement crash recovery.

**Deliverable:** Reliable file transfer under interrupted network conditions.

### MILESTONE 5 — Automation

- Implement background daemon.
- Implement automatic polling.
- Implement configurable schedules.
- Implement incoming session handling.
- Implement unattended queue processing.
- Implement graceful shutdown.

**Deliverable:** Autonomous file transfer agent.

### MILESTONE 6 — Production readiness

- Practical TUI dashboard (`nodemail live` - daemon status, UP/DL stats, current transfer w/progress, queue list, time left for next action. Something similar to [T-Mail's TUI](.github/images.png). Introduce related to this project keybindings from the [original T-Mail help file](.github/t-mail.hlp))
- Security review.
- Performance testing.
- Concurrent transfer testing.
- Network failure simulation.
- Windows and Linux validation.
- Backup and recovery procedures.
- Deployment documentation.
- Release packaging.

**Deliverable:** Production-ready NodeMail release.

---

## INITIAL ACCEPTANCE TEST

Create two independently running nodes.

1. Start Node A and Node B.
2. Register and authenticate both nodes.
3. Disconnect Node B from the network.
4. Queue several files on Node A.
5. Verify that the files remain in the outgoing queue.
6. Restore connectivity.
7. Allow automatic communication.
8. Verify that files arrive at Node B.
9. Verify checksums.
10. Interrupt a large transfer.
11. Restart the receiving application.
12. Verify that the transfer resumes.
13. Confirm that completed files are not duplicated.
14. Restart both nodes.
15. Verify that transfer history and pending queues remain consistent.

## FINAL INSTRUCTION

Act as a senior Go systems engineer specializing in reliable distributed file transfer.

Begin with Milestone 1.

Do not implement all milestones at once.

For each milestone:
- Explain the implementation.
- Identify architectural decisions.
- Write the code.
- Add automated tests.
- Execute tests.
- Resolve failures.
- Update documentation.
- Report progress.

Do not introduce functionality outside the defined project scope without explaining why it is necessary.

The goal is a small, dependable, autonomous file transfer agent.

**Preserve the philosophy of T-Mail. Build everything else for the modern world.**