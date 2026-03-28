// Package store handles reading/writing .cairn/ data on disk.
//
// Tasks are directories named by integer ID:
//
//	.cairn/tasks/12/meta.toml           — global task 12
//	.cairn/tasks/12/tasks/1/meta.toml   — subtask 12/1
//	.cairn/tasks/12/tasks/1/tasks/5/    — subtask 12/1/5
//
// Each task directory may contain:
//
//	meta.toml   — task metadata
//	docs/       — attached documents (optional)
//	tasks/      — subtask directories (optional)
package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"peios.dev/cairn/internal/config"
)

// Store is rooted at a .cairn/ directory.
type Store struct {
	Root string // absolute path to .cairn/
}

// Find walks up from dir looking for a .cairn/ directory.
func Find(dir string) (*Store, error) {
	for {
		candidate := filepath.Join(dir, ".cairn")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			abs, err := filepath.Abs(candidate)
			if err != nil {
				return nil, err
			}
			return &Store{Root: abs}, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, fmt.Errorf("no .cairn/ directory found (run 'cairn init')")
		}
		dir = parent
	}
}

// Init creates a .cairn/ directory with initial structure.
func Init(dir string) (*Store, error) {
	root := filepath.Join(dir, ".cairn")
	if _, err := os.Stat(root); err == nil {
		return nil, fmt.Errorf(".cairn/ already exists")
	}

	if err := os.MkdirAll(filepath.Join(root, "tasks"), 0755); err != nil {
		return nil, fmt.Errorf("creating .cairn/: %w", err)
	}

	cfg := &config.Config{}
	cfg.Cairn.NextID = 1
	if err := config.Save(root, cfg); err != nil {
		return nil, fmt.Errorf("writing cairn.toml: %w", err)
	}

	// Write empty milestones.toml
	msPath := filepath.Join(root, "milestones.toml")
	if err := os.WriteFile(msPath, []byte(""), 0644); err != nil {
		return nil, fmt.Errorf("writing milestones.toml: %w", err)
	}

	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	return &Store{Root: abs}, nil
}

// Config loads the cairn.toml config.
func (s *Store) Config() (*config.Config, error) {
	return config.Load(s.Root)
}

// SaveConfig writes the cairn.toml config.
func (s *Store) SaveConfig(cfg *config.Config) error {
	return config.Save(s.Root, cfg)
}

// NextID allocates the next global task ID and saves the config.
func (s *Store) NextID() (int, error) {
	cfg, err := s.Config()
	if err != nil {
		return 0, fmt.Errorf("reading config: %w", err)
	}
	id := cfg.Cairn.NextID
	cfg.Cairn.NextID++
	if err := s.SaveConfig(cfg); err != nil {
		return 0, fmt.Errorf("saving config: %w", err)
	}
	return id, nil
}

// refToDiskPath converts a task ref like "12" or "12/1/5" to a disk
// path relative to .cairn/tasks/.
func refToDiskPath(ref string) (string, error) {
	parts := strings.Split(ref, "/")
	diskParts := make([]string, 0, len(parts)*2-1)
	for i, p := range parts {
		if _, err := strconv.Atoi(p); err != nil {
			return "", fmt.Errorf("invalid ref %q: segment %q is not an integer", ref, p)
		}
		if i > 0 {
			diskParts = append(diskParts, "tasks")
		}
		diskParts = append(diskParts, p)
	}
	return filepath.Join(diskParts...), nil
}

// TaskDir returns the absolute path to a task's directory.
func (s *Store) TaskDir(ref string) (string, error) {
	disk, err := refToDiskPath(ref)
	if err != nil {
		return "", err
	}
	return filepath.Join(s.Root, "tasks", disk), nil
}

// MetaPath returns the absolute path to a task's meta.toml.
func (s *Store) MetaPath(ref string) (string, error) {
	dir, err := s.TaskDir(ref)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "meta.toml"), nil
}

// DocsDir returns the absolute path to a task's docs/ directory.
func (s *Store) DocsDir(ref string) (string, error) {
	dir, err := s.TaskDir(ref)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "docs"), nil
}

// SubtasksDir returns the absolute path to a task's tasks/ directory.
func (s *Store) SubtasksDir(ref string) (string, error) {
	dir, err := s.TaskDir(ref)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tasks"), nil
}

// Exists checks if a task exists.
func (s *Store) Exists(ref string) bool {
	p, err := s.MetaPath(ref)
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}

// refID extracts the final ID segment from a ref.
func refID(ref string) int {
	parts := strings.Split(ref, "/")
	id, _ := strconv.Atoi(parts[len(parts)-1])
	return id
}

// refParent returns the parent ref, or "" for top-level tasks.
func refParent(ref string) string {
	i := strings.LastIndex(ref, "/")
	if i < 0 {
		return ""
	}
	return ref[:i]
}

// isTopLevel returns true if the ref has no parent.
func isTopLevel(ref string) bool {
	return !strings.Contains(ref, "/")
}
