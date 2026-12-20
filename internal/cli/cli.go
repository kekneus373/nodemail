package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"nodemail/internal/config"
	"nodemail/internal/identity"
	"nodemail/internal/logging"
	"nodemail/internal/storage"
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
