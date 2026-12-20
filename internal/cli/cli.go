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
