# Backup and Recovery

## Backup

Create an atomic metadata backup and configuration copy:

```sh
nodemail backup --destination /secure/backups/nodemail-2026
```

Also back up the complete state directory for maximum recoverability:

```sh
tar -czf nodemail-state.tar.gz ~/.nodemail
```

Stop the daemon before taking filesystem-level copies. Keep private keys and
configuration backups encrypted and restricted to the node operator.

## Recovery

1. Stop the daemon.
2. Restore the state directory or copy `nodemail.db` and `config.yaml` to the
   intended state location.
3. Restore identity and spool/archive directories together.
4. Start the node.
5. Run `nodemail status` and `nodemail queue`.

Transfers marked `in_progress` are automatically returned to `pending` at
startup. Pending outgoing transfers remain in the durable queue and retry when
the configured peers become reachable. Completed entries are not re-sent by
duplicate-safe processing.
