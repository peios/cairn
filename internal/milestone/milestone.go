// Package milestone defines the milestone data model.
package milestone

// Status represents a milestone's state.
type Status string

const (
	StatusOpen   Status = "open"
	StatusClosed Status = "closed"
)

func (s Status) Valid() bool {
	return s == StatusOpen || s == StatusClosed
}

// Milestone is a release target.
type Milestone struct {
	Name        string `toml:"name"`
	Description string `toml:"description,omitempty"`
	Order       int    `toml:"order"`
	Status      Status `toml:"status"`
}

// File is the TOML structure for milestones.toml.
type File struct {
	Milestones []Milestone `toml:"milestone"`
}
