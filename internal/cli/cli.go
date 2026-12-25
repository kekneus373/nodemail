package cli

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
	"nodemail/internal/config"
	"nodemail/internal/identity"
	"nodemail/internal/logging"
	"nodemail/internal/scheduler"
	"nodemail/internal/session"
	"nodemail/internal/storage"
	"nodemail/internal/transport"
	"nodemail/internal/tui"
)

var configPath string

func Execute() error {
	root, err := rootCommand()
	if err != nil {
		return err
	}
	return root.Execute()
}

func defaultConfigPath() (string, error) {
	if value := os.Getenv("NODEMAIL_CONFIG"); value != "" {
		return value, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".nodemail", "config.yaml"), nil
}

func rootCommand() (*cobra.Command, error) {
	path, err := defaultConfigPath()
	if err != nil {
		return nil, err
	}

	root := &cobra.Command{
		Use:           "nodemail",
		Short:         "Reliable asynchronous file transfer",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVar(&configPath, "config", path, "configuration file")
	root.AddCommand(initCommand())
	root.AddCommand(statusCommand())
	root.AddCommand(nodeCommand())
	root.AddCommand(sendCommand())
	root.AddCommand(queueCommand())
	root.AddCommand(transferCommand())
	root.AddCommand(startCommand())
	root.AddCommand(pollCommand())
	root.AddCommand(liveCommand())
	root.AddCommand(backupCommand())
	root.AddCommand(dbCommand())
	return root, nil
}

func initCommand() *cobra.Command {
	var force bool
	command := &cobra.Command{
		Use:   "init",
		Short: "Initialize a NodeMail node",
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := os.Stat(configPath); err == nil && !force {
				return fmt.Errorf("node already initialized at %q (use --force to replace)", configPath)
			}

			baseDir := filepath.Dir(configPath)
			cfg := config.Default(baseDir)
			id, err := identity.Create(cfg.Identity.PrivateKey)
			if err != nil {
				return err
			}
			cfg.Identity.NodeID = id.NodeID
			cfg.Identity.PublicKey = id.PublicKeyBase64()
			if err := storage.EnsureDirectories(
				filepath.Join(baseDir, "identity"),
				cfg.Storage.Spool,
				cfg.Storage.Archive,
				filepath.Dir(cfg.Storage.Database),
				filepath.Dir(cfg.Logging.File),
			); err != nil {
				return err
			}
			if err := config.Save(configPath, cfg); err != nil {
				return err
			}
			store, err := storage.Open(cfg.Storage.Database)
			if err != nil {
				return err
			}
			defer store.Close()
			ctx := context.Background()
			if err := store.SetMetadata(ctx, "node_id", id.NodeID); err != nil {
				return err
			}
			logger, err := logging.Open(cfg.Logging.Level, cfg.Logging.File)
			if err != nil {
				return err
			}
			defer logger.Close()
			logger.Info("node initialized", "node_id", id.NodeID)
			fmt.Printf("Initialized node %s\n", id.NodeID)
			fmt.Printf("Public key: %s\n", id.PublicKeyBase64())
			fmt.Printf("Config: %s\n", configPath)
			return nil
		},
	}
	command.Flags().BoolVar(&force, "force", false, "replace an existing node")
	return command
}

func statusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show node status",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadAndValidateConfig()
			if err != nil {
				return err
			}
			id, err := identity.Load(cfg.Identity.PrivateKey)
			if err != nil {
				return err
			}
			store, err := storage.Open(cfg.Storage.Database)
			if err != nil {
				return err
			}
			defer store.Close()
			if err := store.Ping(context.Background()); err != nil {
				return err
			}
			fmt.Printf("Node ID: %s\n", id.NodeID)
			fmt.Printf("Public key: %s\n", id.PublicKeyBase64())
			fmt.Printf("Status: ready\n")
			fmt.Printf("Config: %s\n", configPath)
			fmt.Printf("Database: %s\n", cfg.Storage.Database)
			fmt.Printf("Spool: %s\n", cfg.Storage.Spool)
			fmt.Printf("Archive: %s\n", cfg.Storage.Archive)
			return nil
		},
	}
}

func nodeCommand() *cobra.Command {
	command := &cobra.Command{
		Use:   "node",
		Short: "Manage node identity",
	}
	var peerAddress string
	var peerPublicKey string
	addCommand := &cobra.Command{
		Use:   "add <node-id>",
		Short: "Authorize a peer node",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadAndValidateConfig()
			if err != nil {
				return err
			}
			if peerAddress == "" || peerPublicKey == "" {
				return fmt.Errorf("--address and --public-key are required")
			}
			publicKey, err := transport.ParsePublicKey(peerPublicKey)
			if err != nil {
				return fmt.Errorf("invalid peer public key: %w", err)
			}
			derivedNodeID, err := identity.NodeIDForPublicKey(publicKey)
			if err != nil {
				return fmt.Errorf("invalid peer public key: %w", err)
			}
			if args[0] != derivedNodeID {
				return fmt.Errorf("node ID %q does not match peer public key (expected %q)", args[0], derivedNodeID)
			}
			for _, peer := range cfg.Peers {
				if peer.NodeID == args[0] {
					return fmt.Errorf("peer %s is already registered", args[0])
				}
			}
			cfg.Peers = append(cfg.Peers, config.PeerConfig{
				NodeID: args[0], Address: peerAddress, PublicKey: peerPublicKey,
			})
			if err := config.Save(configPath, cfg); err != nil {
				return err
			}
			fmt.Printf("Added peer %s\n", args[0])
			return nil
		},
	}
	addCommand.Flags().StringVar(&peerAddress, "address", "", "peer TCP address")
	addCommand.Flags().StringVar(&peerPublicKey, "public-key", "", "peer Ed25519 public key")
	command.AddCommand(addCommand)
	command.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List local node identity",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadAndValidateConfig()
			if err != nil {
				return err
			}
			id, err := identity.Load(cfg.Identity.PrivateKey)
			if err != nil {
				return err
			}
			fmt.Printf("%s\n", id.NodeID)
			return nil
		},
	})
	return command
}

func sendCommand() *cobra.Command {
	var peerNodeID string
	var priority int
	command := &cobra.Command{
		Use:   "send <file>",
		Short: "Register a file in the outgoing queue",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadAndValidateConfig()
			if err != nil {
				return err
			}
			if peerNodeID == "" {
				return fmt.Errorf("--to is required")
			}
			if err := storage.EnsureDirectories(cfg.Storage.Spool); err != nil {
				return err
			}
			stagedPath, checksum, size, err := storage.StageFile(args[0], cfg.Storage.Spool)
			if err != nil {
				return err
			}
			store, err := storage.Open(cfg.Storage.Database)
			if err != nil {
				return err
			}
			defer store.Close()
			transfer, err := store.RegisterOutgoing(
				context.Background(),
				peerNodeID,
				filepath.Base(args[0]),
				stagedPath,
				size,
				checksum,
				priority,
			)
			if errors.Is(err, storage.ErrDuplicate) {
				return fmt.Errorf("duplicate: this file is already queued or delivered to peer %s", peerNodeID)
			}
			if err != nil {
				return err
			}
			fmt.Printf("Queued %s\n", transfer.ID)
			fmt.Printf("Peer: %s\n", transfer.PeerNodeID)
			fmt.Printf("File: %s (%d bytes)\n", transfer.FileName, transfer.Size)
			fmt.Printf("Checksum: sha256:%s\n", transfer.Checksum)
			return nil
		},
	}
	command.Flags().StringVar(&peerNodeID, "to", "", "destination node ID")
	command.Flags().IntVar(&priority, "priority", 50, "queue priority from 0 to 100")
	return command
}

func queueCommand() *cobra.Command {
	var direction string
	var status string
	command := &cobra.Command{
		Use:   "queue",
		Short: "List persistent outgoing and incoming queue entries",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadAndValidateConfig()
			if err != nil {
				return err
			}
			store, err := storage.Open(cfg.Storage.Database)
			if err != nil {
				return err
			}
			defer store.Close()
			transfers, err := store.ListQueue(context.Background(), direction, status)
			if err != nil {
				return err
			}
			for _, transfer := range transfers {
				fmt.Printf("%s  %-9s  %-11s  %s  %s  %d bytes\n",
					transfer.ID, transfer.Direction, transfer.Status,
					transfer.PeerNodeID, transfer.FileName, transfer.Size)
			}
			return nil
		},
	}
	command.Flags().StringVar(&direction, "direction", "all", "filter: all, outgoing, or incoming")
	command.Flags().StringVar(&status, "status", "all", "filter queue status")
	return command
}

func transferCommand() *cobra.Command {
	command := &cobra.Command{
		Use:   "transfer",
		Short: "Inspect transfer history",
	}
	command.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List transfers",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadAndValidateConfig()
			if err != nil {
				return err
			}
			store, err := storage.Open(cfg.Storage.Database)
			if err != nil {
				return err
			}
			defer store.Close()
			transfers, err := store.ListQueue(context.Background(), "all", "all")
			if err != nil {
				return err
			}
			for _, transfer := range transfers {
				fmt.Printf("%s  %-9s  %-11s  %s\n",
					transfer.ID, transfer.Direction, transfer.Status, transfer.FileName)
			}
			return nil
		},
	})
	command.AddCommand(&cobra.Command{
		Use:   "inspect <transfer-id>",
		Short: "Inspect one transfer",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadAndValidateConfig()
			if err != nil {
				return err
			}
			store, err := storage.Open(cfg.Storage.Database)
			if err != nil {
				return err
			}
			defer store.Close()
			transfer, err := store.Inspect(context.Background(), args[0])
			if err != nil {
				return err
			}
			fmt.Printf("ID: %s\n", transfer.ID)
			fmt.Printf("Direction: %s\n", transfer.Direction)
			fmt.Printf("Peer: %s\n", transfer.PeerNodeID)
			fmt.Printf("File: %s\n", transfer.FileName)
			fmt.Printf("Size: %d\n", transfer.Size)
			fmt.Printf("Checksum: sha256:%s\n", transfer.Checksum)
			fmt.Printf("Status: %s\n", transfer.Status)
			fmt.Printf("Priority: %d\n", transfer.Priority)
			fmt.Printf("Retry count: %d\n", transfer.RetryCount)
			fmt.Printf("Staged path: %s\n", transfer.StagedPath)
			fmt.Printf("Created: %s\n", transfer.CreatedAt)
			fmt.Printf("Updated: %s\n", transfer.UpdatedAt)
			if transfer.LastError != "" {
				fmt.Printf("Last error: %s\n", transfer.LastError)
			}
			return nil
		},
	})
	return command
}

func startCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "start",
		Short: "Start the TCP transfer listener",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadAndValidateConfig()
			if err != nil {
				return err
			}
			id, err := identity.Load(cfg.Identity.PrivateKey)
			if err != nil {
				return err
			}
			store, err := storage.Open(cfg.Storage.Database)
			if err != nil {
				return err
			}
			defer store.Close()
			recovered, err := store.RecoverInterruptedTransfers(context.Background())
			if err != nil {
				return err
			}
			logger, err := logging.Open(cfg.Logging.Level, cfg.Logging.File)
			if err != nil {
				return err
			}
			defer logger.Close()
			if recovered > 0 {
				fmt.Printf("Recovered %d interrupted transfer(s)\n", recovered)
				logger.Info("interrupted transfers recovered", "count", recovered)
			}
			server := session.NewServer(cfg, id, store)
			tlsConfig, err := server.TLSConfig()
			if err != nil {
				return err
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			listener, err := sessionListen(ctx, cfg.Listen, tlsConfig)
			if err != nil {
				return err
			}
			defer listener.Close()
			fmt.Printf("Listening on %s\n", cfg.Listen)
			logger.Info("node started", "node_id", id.NodeID, "listen", cfg.Listen)

			go func() {
				for {
					conn, err := listener.Accept()
					if err != nil {
						return
					}
					go server.Handle(conn)
				}
			}()
			client := session.NewClient(cfg, id, store)
			autoScheduler := scheduler.New(cfg.Scheduler, cfg.Peers, func(ctx context.Context, peer config.PeerConfig) error {
				pollCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
				defer cancel()
				return client.SendTo(pollCtx, peer)
			})
			autoScheduler.SetErrorHandler(func(peer config.PeerConfig, err error) {
				logger.Error("peer poll failed", "peer", peer.NodeID, "address", peer.Address, "error", err)
			})
			go autoScheduler.Run(ctx)
			signals := make(chan os.Signal, 1)
			signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
			<-signals
			return nil
		},
	}
}

func sessionListen(ctx context.Context, address string, tlsConfig *tls.Config) (net.Listener, error) {
	base, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	listener := tls.NewListener(base, tlsConfig)
	go func() {
		<-ctx.Done()
		listener.Close()
	}()
	return listener, nil
}

func pollCommand() *cobra.Command {
	var peerNodeID string
	command := &cobra.Command{
		Use:   "poll",
		Short: "Connect to a peer and transfer pending outgoing files",
		RunE: func(cmd *cobra.Command, args []string) error {
			if peerNodeID == "" {
				return fmt.Errorf("--to is required")
			}
			cfg, err := loadAndValidateConfig()
			if err != nil {
				return err
			}
			var peer *config.PeerConfig
			for i := range cfg.Peers {
				if cfg.Peers[i].NodeID == peerNodeID {
					peer = &cfg.Peers[i]
					break
				}
			}
			if peer == nil {
				return fmt.Errorf("peer %s is not registered", peerNodeID)
			}
			id, err := identity.Load(cfg.Identity.PrivateKey)
			if err != nil {
				return err
			}
			store, err := storage.Open(cfg.Storage.Database)
			if err != nil {
				return err
			}
			defer store.Close()
			client := session.NewClient(cfg, id, store)
			if err := client.SendTo(context.Background(), *peer); err != nil {
				return err
			}
			fmt.Printf("Polled peer %s\n", peerNodeID)
			return nil
		},
	}
	command.Flags().StringVar(&peerNodeID, "to", "", "peer node ID")
	return command
}

func liveCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "live",
		Short: "Display the NodeMail terminal dashboard",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadAndValidateConfig()
			if err != nil {
				return err
			}
			id, err := identity.Load(cfg.Identity.PrivateKey)
			if err != nil {
				return err
			}
			store, err := storage.Open(cfg.Storage.Database)
			if err != nil {
				return err
			}
			defer store.Close()
			logger, err := logging.Open(cfg.Logging.Level, cfg.Logging.File)
			if err != nil {
				return err
			}
			defer logger.Close()
			model := tui.New(cfg, store, id.NodeID)
			client := session.NewClient(cfg, id, store)
			model.SetPollFunc(func() error {
				var firstErr error
				for i := range cfg.Peers {
					pollCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					err := client.SendTo(pollCtx, cfg.Peers[i])
					cancel()
					if err != nil && firstErr == nil {
						firstErr = err
					}
					if err != nil {
						logger.Error("peer poll failed", "peer", cfg.Peers[i].NodeID, "address", cfg.Peers[i].Address, "error", err)
					}
				}
				return firstErr
			})
			program := tea.NewProgram(model, tea.WithAltScreen())
			_, err = program.Run()
			return err
		},
	}
}

func backupCommand() *cobra.Command {
	var destination string
	command := &cobra.Command{
		Use:   "backup",
		Short: "Create a durable backup of configuration and transfer metadata",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadAndValidateConfig()
			if err != nil {
				return err
			}
			if destination == "" {
				destination = filepath.Join(filepath.Dir(configPath), "backups",
					time.Now().UTC().Format("20060102T150405Z"))
			}
			if err := os.MkdirAll(destination, 0o700); err != nil {
				return err
			}
			store, err := storage.Open(cfg.Storage.Database)
			if err != nil {
				return err
			}
			defer store.Close()
			if err := store.Backup(context.Background(), filepath.Join(destination, "nodemail.db")); err != nil {
				return err
			}
			data, err := os.ReadFile(configPath)
			if err != nil {
				return err
			}
			configBackup := filepath.Join(destination, "config.yaml")
			if err := os.WriteFile(configBackup, data, 0o600); err != nil {
				return err
			}
			fmt.Printf("Backup created at %s\n", destination)
			return nil
		},
	}
	command.Flags().StringVar(&destination, "destination", "", "backup directory")
	return command
}

func dbCommand() *cobra.Command {
	command := &cobra.Command{
		Use:   "db",
		Short: "Perform database maintenance",
	}
	var force bool
	purge := &cobra.Command{
		Use:   "purge",
		Short: "Remove all indexed transfers",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !force {
				return fmt.Errorf("database purge requires --force")
			}
			cfg, err := loadAndValidateConfig()
			if err != nil {
				return err
			}
			store, err := storage.Open(cfg.Storage.Database)
			if err != nil {
				return err
			}
			defer store.Close()
			purged, err := store.PurgeTransfers(context.Background())
			if err != nil {
				return err
			}
			fmt.Printf("Purged %d indexed transfer(s)\n", purged)
			return nil
		},
	}
	purge.Flags().BoolVar(&force, "force", false, "confirm removal of all indexed transfers")
	command.AddCommand(purge)
	return command
}

func loadAndValidateConfig() (config.Config, error) {
	cfg, err := config.Load(configPath)
	if errors.Is(err, os.ErrNotExist) {
		return config.Config{}, fmt.Errorf("node is not initialized: run 'nodemail init'")
	}
	if err != nil {
		return config.Config{}, err
	}
	if cfg.Identity.NodeID == "" || cfg.Identity.PrivateKey == "" {
		return config.Config{}, fmt.Errorf("invalid configuration: missing identity")
	}
	return cfg, nil
}
