package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Identity    IdentityConfig    `yaml:"identity"`
	Storage     StorageConfig     `yaml:"storage"`
	Logging     LoggingConfig     `yaml:"logging"`
	Peers       []PeerConfig      `yaml:"peers"`
	Listen      string            `yaml:"listen"`
	Reliability ReliabilityConfig `yaml:"reliability"`
	Scheduler   SchedulerConfig   `yaml:"scheduler"`
}

type SchedulerConfig struct {
	PollIntervalSeconds int  `yaml:"poll_interval_seconds"`
	PollImmediately     bool `yaml:"poll_immediately"`
	MaxConcurrentPeers  int  `yaml:"max_concurrent_peers"`
}

type ReliabilityConfig struct {
	MaxRetries        int `yaml:"max_retries"`
	RetryDelaySeconds int `yaml:"retry_delay_seconds"`
	ChunkSize         int `yaml:"chunk_size"`
}

type IdentityConfig struct {
	NodeID     string `yaml:"node_id"`
	PrivateKey string `yaml:"private_key"`
	PublicKey  string `yaml:"public_key"`
}

type PeerConfig struct {
	NodeID    string `yaml:"node_id"`
	Address   string `yaml:"address"`
	PublicKey string `yaml:"public_key"`
}

type StorageConfig struct {
	Database string `yaml:"database"`
	Spool    string `yaml:"spool"`
	Archive  string `yaml:"archive"`
}

type LoggingConfig struct {
	Level string `yaml:"level"`
	File  string `yaml:"file"`
}

const DefaultListenAddress = "127.0.0.1:2777"

func Default(baseDir string) Config {
	return Config{
		Identity: IdentityConfig{
			PrivateKey: filepath.Join(baseDir, "identity", "node.key"),
		},
		Storage: StorageConfig{
			Database: filepath.Join(baseDir, "data", "nodemail.db"),
			Spool:    filepath.Join(baseDir, "spool"),
			Archive:  filepath.Join(baseDir, "archive"),
		},
		Logging: LoggingConfig{
			Level: "info",
			File:  filepath.Join(baseDir, "logs", "nodemail.log"),
		},
		Listen: DefaultListenAddress,
		Reliability: ReliabilityConfig{
			MaxRetries:        10,
			RetryDelaySeconds: 30,
			ChunkSize:         1024 * 1024,
		},
		Scheduler: SchedulerConfig{
			PollIntervalSeconds: 60,
			PollImmediately:     true,
			MaxConcurrentPeers:  4,
		},
	}
}

func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %q: %w", path, err)
	}
	if cfg.Listen == "" {
		cfg.Listen = DefaultListenAddress
	}
	return cfg, nil
}

func Save(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	return nil
}
