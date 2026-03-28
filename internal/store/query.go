package store

import (
	"sort"
	"strconv"
	"strings"

	"peios.dev/cairn/internal/task"
)

// IsBlocked returns true if any of the task's depends_on targets are
// not done.
func (s *Store) IsBlocked(tf task.TaskFile) (bool, error) {
	if len(tf.DependsOn) == 0 {
		return false, nil
	}
	for _, depID := range tf.DependsOn {
		depRef := intToRef(depID)
		dep, err := s.ReadMeta(depRef)
		if err != nil {
			// Dependency not found — treat as blocked
			return true, nil
		}
		if dep.Status != task.StatusDone {
			return true, nil
		}
	}
	return false, nil
}

// FindDependents returns all task refs that have depID in their depends_on.
func (s *Store) FindDependents(depID int) ([]string, error) {
	var result []string
	err := s.Walk(func(ref string, tf task.TaskFile) error {
		for _, d := range tf.DependsOn {
			if d == depID {
				result = append(result, ref)
				break
			}
		}
		return nil
	})
	return result, err
}

// ListFiltered returns tasks matching the given filters.
type ListFilter struct {
	Status    task.Status
	Product   string
	Milestone string
	Unblocked bool
	Blocked   bool
	TopLevel  bool // only global tasks, no subtasks
}

func (s *Store) ListFiltered(f ListFilter) ([]*task.Task, error) {
	trees, err := s.WalkTree("")
	if err != nil {
		return nil, err
	}

	var result []*task.Task
	collectFiltered(trees, f, &result)

	// Sort by priority (lower first), then by ID
	sort.Slice(result, func(i, j int) bool {
		pi, pj := effectivePriority(result[i]), effectivePriority(result[j])
		if pi != pj {
			return pi < pj
		}
		return result[i].ID < result[j].ID
	})

	return result, nil
}

func collectFiltered(tasks []*task.Task, f ListFilter, result *[]*task.Task) {
	for _, t := range tasks {
		show := true

		if f.Status != "" && t.File.Status != f.Status {
			show = false
		}
		if f.Product != "" && t.File.Product != f.Product {
			show = false
		}
		if f.Milestone != "" && t.File.Milestone != f.Milestone {
			show = false
		}
		if f.Unblocked && (t.Blocked || t.File.Status == task.StatusDone) {
			show = false
		}
		if f.Blocked && !t.Blocked {
			show = false
		}
		if f.TopLevel && strings.Contains(t.Ref, "/") {
			show = false
		}

		if show {
			*result = append(*result, t)
		}

		if !f.TopLevel {
			collectFiltered(t.Children, f, result)
		}
	}
}

func effectivePriority(t *task.Task) int {
	if t.File.Priority != nil {
		return *t.File.Priority
	}
	return 999999 // no priority sorts last
}

func intToRef(id int) string {
	return strconv.Itoa(id)
}
