# Deployment

## Linux

Build or copy the standalone binary:

```sh
make build-linux
```

Create a node, register peers, and start the daemon:

```sh
./dist/nodemail-linux-amd64 init
./dist/nodemail-linux-amd64 node add nm1-peer --address peer.example:2777 --public-key <base64-key>
./dist/nodemail-linux-amd64 start
```

Run the daemon under a service manager and set `NODEMAIL_CONFIG` to an explicit
per-node configuration path. Restrict the state directory and private key to the
service account. The process must remain able to write its database, spool,
archive, and log directories.

## Windows

Build or copy the standalone binary:

```text
make build-windows
```

Set `NODEMAIL_CONFIG` to an absolute config path, initialize the node, and run
`nodemail-windows-amd64.exe start` as a scheduled task or service.

## Network

Expose only the configured TCP listener to authorized peers. TLS 1.3 and explicit
peer public-key authorization are required. Do not expose the listener through a
port-forwarding service without firewall rules for expected peers.
