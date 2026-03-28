package store

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	"peios.dev/cairn/internal/task"
)

// ReadMeta reads a task's meta.toml.
func (s *Store) ReadMeta(ref string) (task.TaskFile, error) {
	var tf task.TaskFile
	path, err := s.MetaPath(ref)
	if err != nil {
		return tf, err
	}
	if _, err := toml.DecodeFile(path, &tf); err != nil {
		return tf, fmt.Errorf("reading %s: %w", ref, err)
	}
	return tf, nil
}

// WriteMeta writes a task's meta.toml.
func (s *Store) WriteMeta(ref string, tf task.TaskFile) error {
	path, err := s.MetaPath(ref)
	if err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("writing %s: %w", ref, err)
	}
	defer f.Close()

	enc := toml.NewEncoder(f)
	return enc.Encode(tf)
}

// CreateTask creates a new global task and returns its ID.
func (s *Store) CreateTask(title string, meta task.Meta) (int, error) {
	id, err := s.NextID()
	if err != nil {
		return 0, err
	}

	ref := strconv.Itoa(id)
	dir, err := s.TaskDir(ref)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return 0, fmt.Errorf("creating task directory: %w", err)
	}

	meta.Title = title
	if meta.Status == "" {
		meta.Status = task.StatusTodo
	}
	if meta.Created == "" {
		meta.Created = task.Today()
	}

	tf := task.TaskFile{Meta: meta}
	if err := s.WriteMeta(ref, tf); err != nil {
		os.RemoveAll(dir)
		return 0, err
	}
	return id, nil
}

// CreateSubtask creates a subtask under the given parent ref.
func (s *Store) CreateSubtask(parentRef string, title string, meta task.Meta) (string, error) {
	ptf, err := s.ReadMeta(parentRef)
	if err != nil {
		return "", fmt.Errorf("reading parent %s: %w", parentRef, err)
	}

	subID := ptf.Cairn.NextSubtask
	if subID == 0 {
		subID = 1
	}
	ptf.Cairn.NextSubtask = subID + 1
	ptf.Updated = task.Today()
	if err := s.WriteMeta(parentRef, ptf); err != nil {
		return "", fmt.Errorf("updating parent: %w", err)
	}

	subRef := fmt.Sprintf("%s/%d", parentRef, subID)
	dir, err := s.TaskDir(subRef)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("creating subtask directory: %w", err)
	}

	meta.Title = title
	if meta.Status == "" {
		meta.Status = task.StatusTodo
	}
	if meta.Created == "" {
		meta.Created = task.Today()
	}

	tf := task.TaskFile{Meta: meta}
	if err := s.WriteMeta(subRef, tf); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return subRef, nil
}

// RemoveTask removes a task directory.
func (s *Store) RemoveTask(ref string) error {
	dir, err := s.TaskDir(ref)
	if err != nil {
		return err
	}
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return fmt.Errorf("task not found: %s", ref)
	}
	return os.RemoveAll(dir)
}

// Walk visits every task in the store, calling fn with the ref and
// its meta. Walks the full tree including subtasks.
func (s *Store) Walk(fn func(ref string, tf task.TaskFile) error) error {
	tasksRoot := filepath.Join(s.Root, "tasks")
	return filepath.Walk(tasksRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.Name() != "meta.toml" {
			return nil
		}
		dir := filepath.Dir(path)
		rel, err := filepath.Rel(tasksRoot, dir)
		if err != nil {
			return err
		}
		ref := diskToRef(rel)
		tf, err := s.ReadMeta(ref)
		if err != nil {
			return fmt.Errorf("reading %s: %w", ref, err)
		}
		return fn(ref, tf)
	})
}

// WalkTree builds a tree of tasks. If prefix is non-empty, only tasks
// under that prefix are included. Computes blocked state.
func (s *Store) WalkTree(prefix string) ([]*task.Task, error) {
	// Collect all tasks
	type entry struct {
		ref string
		tf  task.TaskFile
	}
	var all []entry

	err := s.Walk(func(ref string, tf task.TaskFile) error {
		if prefix == "" || ref == prefix || strings.HasPrefix(ref, prefix+"/") {
			all = append(all, entry{ref, tf})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Build status map for blocked computation
	statusMap := make(map[int]task.Status)
	for _, e := range all {
		if isTopLevel(e.ref) {
			statusMap[refID(e.ref)] = e.tf.Status
		}
	}
	// Also need statuses for deps outside the prefix
	if prefix != "" {
		s.Walk(func(ref string, tf task.TaskFile) error {
			if isTopLevel(ref) {
				statusMap[refID(ref)] = tf.Status
			}
			return nil
		})
	}

	// Build task map
	taskMap := make(map[string]*task.Task)
	for _, e := range all {
		t := &task.Task{
			ID:   refID(e.ref),
			Ref:  e.ref,
			File: e.tf,
		}

		// Compute blocked state
		for _, depID := range e.tf.DependsOn {
			st, ok := statusMap[depID]
			if !ok || st != task.StatusDone {
				t.Blocked = true
				break
			}
		}

		// Check for docs
		docsDir, _ := s.DocsDir(e.ref)
		if info, err := os.Stat(docsDir); err == nil && info.IsDir() {
			entries, _ := os.ReadDir(docsDir)
			t.HasDocs = len(entries) > 0
		}

		taskMap[e.ref] = t
	}

	// Link children to parents
	var roots []*task.Task
	for ref, t := range taskMap {
		parentRef := refParent(ref)
		if parent, ok := taskMap[parentRef]; ok {
			parent.Children = append(parent.Children, t)
		} else {
			roots = append(roots, t)
		}
	}

	// Sort children by ID
	for _, t := range taskMap {
		sort.Slice(t.Children, func(i, j int) bool {
			return t.Children[i].ID < t.Children[j].ID
		})
	}
	sort.Slice(roots, func(i, j int) bool {
		return roots[i].ID < roots[j].ID
	})

	return roots, nil
}

// diskToRef converts a disk path relative to .cairn/tasks/ to a ref.
// "12/tasks/1/tasks/5" → "12/1/5"
func diskToRef(disk string) string {
	parts := strings.Split(filepath.ToSlash(disk), "/")
	ref := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "tasks" && p != "" {
			ref = append(ref, p)
		}
	}
	return strings.Join(ref, "/")
}

// PromoteSubtask moves a subtask to a new global task.
func (s *Store) PromoteSubtask(ref string) (int, error) {
	if isTopLevel(ref) {
		return 0, fmt.Errorf("%s is already a global task", ref)
	}

	tf, err := s.ReadMeta(ref)
	if err != nil {
		return 0, fmt.Errorf("reading %s: %w", ref, err)
	}

	// Create new global task with same data
	id, err := s.NextID()
	if err != nil {
		return 0, err
	}

	newRef := strconv.Itoa(id)
	newDir, err := s.TaskDir(newRef)
	if err != nil {
		return 0, err
	}

	// Move the entire subtask directory (preserves docs, sub-subtasks)
	oldDir, err := s.TaskDir(ref)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(newDir), 0755); err != nil {
		return 0, err
	}
	if err := os.Rename(oldDir, newDir); err != nil {
		return 0, fmt.Errorf("moving task: %w", err)
	}

	// Update the meta with new timestamp
	tf.Updated = task.Today()
	if err := s.WriteMeta(newRef, tf); err != nil {
		return 0, err
	}

	return id, nil
}
