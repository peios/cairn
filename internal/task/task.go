// Package task defines the task data model.
package task

import "time"

// Status represents a task's stored state.
type Status string

const (
	StatusTodo   Status = "todo"
	StatusActive Status = "active"
	StatusDone   Status = "done"
)

func (s Status) Valid() bool {
	switch s {
	case StatusTodo, StatusActive, StatusDone:
		return true
	}
	return false
}

// Meta is the task data stored in meta.toml.
type Meta struct {
	Title       string `toml:"title"`
	Status      Status `toml:"status"`
	Product     string `toml:"product,omitempty"`
	Source      string `toml:"source,omitempty"`
	Spec        string `toml:"spec,omitempty"`
	Milestone   string `toml:"milestone,omitempty"`
	Priority    *int   `toml:"priority,omitempty"`
	Order       *int   `toml:"order,omitempty"`
	Created     string `toml:"created"`
	Updated     string `toml:"updated,omitempty"`
	DependsOn   []int  `toml:"depends_on,omitempty"`
	Description string `toml:"description,omitempty"`
}

// CairnMeta is tool-managed state in the [cairn] section.
type CairnMeta struct {
	NextSubtask int `toml:"next_subtask,omitempty"`
}

// TaskFile is the full meta.toml structure.
type TaskFile struct {
	Meta
	Cairn CairnMeta `toml:"cairn,omitempty"`
}

// Task is a resolved task with its ID, children, and computed state.
type Task struct {
	ID       int
	Ref      string // display ref: "12" or "12/1"
	File     TaskFile
	Children []*Task
	Blocked  bool // computed: true if any depends_on target is not done
	HasDocs  bool
}

func Today() string {
	return time.Now().Format("2006-01-02")
}
