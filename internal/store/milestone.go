package store

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
	"peios.dev/cairn/internal/milestone"
)

func (s *Store) milestonesPath() string {
	return filepath.Join(s.Root, "milestones.toml")
}

// ReadMilestones reads milestones.toml.
func (s *Store) ReadMilestones() ([]milestone.Milestone, error) {
	var f milestone.File
	if _, err := toml.DecodeFile(s.milestonesPath(), &f); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading milestones: %w", err)
	}
	return f.Milestones, nil
}

// WriteMilestones writes milestones.toml.
func (s *Store) WriteMilestones(ms []milestone.Milestone) error {
	f := milestone.File{Milestones: ms}
	file, err := os.Create(s.milestonesPath())
	if err != nil {
		return fmt.Errorf("writing milestones: %w", err)
	}
	defer file.Close()

	enc := toml.NewEncoder(file)
	return enc.Encode(f)
}

// AddMilestone adds a new milestone.
func (s *Store) AddMilestone(name, description string) error {
	ms, err := s.ReadMilestones()
	if err != nil {
		return err
	}
	for _, m := range ms {
		if m.Name == name {
			return fmt.Errorf("milestone already exists: %s", name)
		}
	}

	order := 0
	for _, m := range ms {
		if m.Order > order {
			order = m.Order
		}
	}

	ms = append(ms, milestone.Milestone{
		Name:        name,
		Description: description,
		Order:       order + 1,
		Status:      milestone.StatusOpen,
	})
	return s.WriteMilestones(ms)
}

// RemoveMilestone removes a milestone by name.
func (s *Store) RemoveMilestone(name string) error {
	ms, err := s.ReadMilestones()
	if err != nil {
		return err
	}
	var filtered []milestone.Milestone
	found := false
	for _, m := range ms {
		if m.Name == name {
			found = true
		} else {
			filtered = append(filtered, m)
		}
	}
	if !found {
		return fmt.Errorf("milestone not found: %s", name)
	}
	return s.WriteMilestones(filtered)
}

// CloseMilestone sets a milestone's status to closed.
func (s *Store) CloseMilestone(name string) error {
	ms, err := s.ReadMilestones()
	if err != nil {
		return err
	}
	found := false
	for i, m := range ms {
		if m.Name == name {
			ms[i].Status = milestone.StatusClosed
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("milestone not found: %s", name)
	}
	return s.WriteMilestones(ms)
}
