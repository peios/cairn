// Package config handles cairn.toml loading and saving.
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// Config is the cairn.toml structure.
type Config struct {
	Cairn CairnSection `toml:"cairn"`
}

// CairnSection holds tool-managed global state.
type CairnSection struct {
	NextID int `toml:"next_id"`
}

// Load reads cairn.toml from the given .cairn/ directory.
func Load(root string) (*Config, error) {
	cfg := &Config{}
	cfg.Cairn.NextID = 1

	path := filepath.Join(root, "cairn.toml")
	if _, err := toml.DecodeFile(path, cfg); err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	return cfg, nil
}

// Save writes cairn.toml to the given .cairn/ directory.
func Save(root string, cfg *Config) error {
	path := filepath.Join(root, "cairn.toml")
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	defer f.Close()

	enc := toml.NewEncoder(f)
	return enc.Encode(cfg)
}
