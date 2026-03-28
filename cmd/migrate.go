package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
	"peios.dev/cairn/internal/config"
	"peios.dev/cairn/internal/milestone"
	"peios.dev/cairn/internal/store"
	"peios.dev/cairn/internal/task"
)

// pmMeta mirrors the old pm task format.
type pmMeta struct {
	Title       string   `toml:"title"`
	Status      string   `toml:"status"`
	Product     string   `toml:"product"`
	Source      string   `toml:"source"`
	Spec        string   `toml:"spec"`
	Milestone   string   `toml:"milestone"`
	Created     string   `toml:"created"`
	Updated     string   `toml:"updated"`
	BlockedBy   []string `toml:"blocked_by"`
	Description string   `toml:"description"`
}

type pmMilestone struct {
	Name        string `toml:"name"`
	Description string `toml:"description"`
	Order       int    `toml:"order"`
	Archived    bool   `toml:"archived"`
}

type pmMilestoneFile struct {
	Milestones []pmMilestone `toml:"milestone"`
}

type pmTask struct {
	path     string // logical path: "pkm/mitigation-lsv"
	meta     pmMeta
	children []*pmTask
}

func cmdMigrate(args []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	pmRoot := filepath.Join(cwd, ".pm")
	if _, err := os.Stat(pmRoot); os.IsNotExist(err) {
		return fmt.Errorf("no .pm/ directory found in current directory")
	}

	cairnRoot := filepath.Join(cwd, ".cairn")
	if _, err := os.Stat(cairnRoot); err == nil {
		return fmt.Errorf(".cairn/ already exists — remove it first or migrate manually")
	}

	// ── Read all pm tasks ─────────────────────────────────────────

	fmt.Println("reading .pm/ tasks...")

	var allTasks []*pmTask
	pmTasksRoot := filepath.Join(pmRoot, "tasks")

	err = filepath.Walk(pmTasksRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.Name() != "meta.toml" {
			return nil
		}
		dir := filepath.Dir(path)
		rel, err := filepath.Rel(pmTasksRoot, dir)
		if err != nil {
			return err
		}
		// Convert disk path to logical: "pkm/tasks/mitigation-lsv" → "pkm/mitigation-lsv"
		parts := strings.Split(filepath.ToSlash(rel), "/")
		var logical []string
		for _, p := range parts {
			if p != "tasks" && p != "" {
				logical = append(logical, p)
			}
		}
		logicalPath := strings.Join(logical, "/")

		var m pmMeta
		if _, err := toml.DecodeFile(path, &m); err != nil {
			return fmt.Errorf("reading %s: %w", logicalPath, err)
		}

		allTasks = append(allTasks, &pmTask{path: logicalPath, meta: m})
		return nil
	})
	if err != nil {
		return fmt.Errorf("walking .pm/tasks/: %w", err)
	}

	fmt.Printf("  found %d tasks\n", len(allTasks))

	// ── Read milestones ───────────────────────────────────────────

	var pmMs pmMilestoneFile
	msPath := filepath.Join(pmRoot, "milestones.toml")
	if _, err := toml.DecodeFile(msPath, &pmMs); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("reading milestones: %w", err)
	}

	// ── Separate top-level tasks from subtasks ────────────────────

	// Sort so parents come before children
	sort.Slice(allTasks, func(i, j int) bool {
		return allTasks[i].path < allTasks[j].path
	})

	// Build set of paths that actually have a meta.toml (real tasks)
	realTasks := map[string]bool{}
	for _, t := range allTasks {
		realTasks[t.path] = true
	}

	// Assign global IDs to all tasks (including parents and flat tasks)
	// Subtasks get locally scoped IDs
	type assignment struct {
		task       *pmTask
		globalID   int    // 0 if subtask
		parentPath string // empty if top-level
		subID      int    // locally scoped ID within parent
	}

	var assignments []assignment
	pathToGlobalID := map[string]int{}
	nextGlobalID := 1
	parentSubCounters := map[string]int{} // parent path → next sub ID

	for _, t := range allTasks {
		if !strings.Contains(t.path, "/") {
			// Top-level task
			a := assignment{
				task:     t,
				globalID: nextGlobalID,
			}
			pathToGlobalID[t.path] = nextGlobalID
			nextGlobalID++
			assignments = append(assignments, a)
		} else {
			// Subtask — check if parent exists as a task
			parentPath := t.path[:strings.LastIndex(t.path, "/")]
			if realTasks[parentPath] {
				// Parent exists — create as subtask
				subID := parentSubCounters[parentPath] + 1
				parentSubCounters[parentPath] = subID
				assignments = append(assignments, assignment{
					task:       t,
					parentPath: parentPath,
					subID:      subID,
				})
			} else {
				// Orphaned subtask — promote to global task
				// Inherit product from the container name if not set
				if t.meta.Product == "" {
					t.meta.Product = parentPath
				}
				a := assignment{
					task:     t,
					globalID: nextGlobalID,
				}
				pathToGlobalID[t.path] = nextGlobalID
				nextGlobalID++
				assignments = append(assignments, a)
				fmt.Printf("  promoted orphan %s → #%d (parent %q has no meta.toml)\n", t.path, a.globalID, parentPath)
			}
		}
	}

	// ── Create .cairn/ ────────────────────────────────────────────

	fmt.Println("creating .cairn/...")

	if err := os.MkdirAll(filepath.Join(cairnRoot, "tasks"), 0755); err != nil {
		return fmt.Errorf("creating .cairn/: %w", err)
	}

	// Write config
	cfg := &config.Config{}
	cfg.Cairn.NextID = nextGlobalID
	if err := config.Save(cairnRoot, cfg); err != nil {
		return err
	}

	// Write milestones
	s := &store.Store{Root: cairnRoot}
	var cairnMs []milestone.Milestone
	for _, m := range pmMs.Milestones {
		cairnMs = append(cairnMs, milestone.Milestone{
			Name:        m.Name,
			Description: m.Description,
			Order:       m.Order,
			Status:      milestone.StatusOpen,
		})
	}
	if err := s.WriteMilestones(cairnMs); err != nil {
		return err
	}
	fmt.Printf("  migrated %d milestones\n", len(cairnMs))

	// ── Write tasks ───────────────────────────────────────────────

	migrated := 0
	for _, a := range assignments {
		pm := a.task.meta

		// Convert status
		status := task.StatusTodo
		switch pm.Status {
		case "todo":
			status = task.StatusTodo
		case "in-progress":
			status = task.StatusActive
		case "blocked":
			// Blocked is now computed — set to todo
			status = task.StatusTodo
		case "done":
			status = task.StatusDone
		}

		// Convert blocked_by paths to depends_on IDs
		var dependsOn []int
		for _, blockerPath := range pm.BlockedBy {
			if id, ok := pathToGlobalID[blockerPath]; ok {
				dependsOn = append(dependsOn, id)
			} else {
				fmt.Printf("  warning: %s blocked_by %q — target not found, skipping dependency\n", a.task.path, blockerPath)
			}
		}

		meta := task.Meta{
			Title:       pm.Title,
			Status:      status,
			Product:     pm.Product,
			Source:      pm.Source,
			Spec:        pm.Spec,
			Milestone:   pm.Milestone,
			Created:     pm.Created,
			Updated:     pm.Updated,
			DependsOn:   dependsOn,
			Description: pm.Description,
		}

		var ref string
		if a.globalID > 0 {
			// Top-level task
			ref = fmt.Sprintf("%d", a.globalID)
		} else {
			// Subtask
			parentID, ok := pathToGlobalID[a.parentPath]
			if !ok {
				fmt.Printf("  warning: subtask %s — parent %q not found, skipping\n", a.task.path, a.parentPath)
				continue
			}
			ref = fmt.Sprintf("%d/%d", parentID, a.subID)
		}

		dir, err := s.TaskDir(ref)
		if err != nil {
			return fmt.Errorf("task dir for %s: %w", ref, err)
		}
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("creating %s: %w", ref, err)
		}

		tf := task.TaskFile{Meta: meta}

		// Set next_subtask counter if this task has children
		if count, ok := parentSubCounters[a.task.path]; ok {
			tf.Cairn.NextSubtask = count + 1
		}

		if err := s.WriteMeta(ref, tf); err != nil {
			return fmt.Errorf("writing %s: %w", ref, err)
		}

		migrated++
	}

	fmt.Printf("  migrated %d tasks\n", migrated)

	// ── Print mapping ─────────────────────────────────────────────

	fmt.Println("\npath → ID mapping:")
	type mapping struct {
		path string
		id   int
	}
	var mappings []mapping
	for path, id := range pathToGlobalID {
		mappings = append(mappings, mapping{path, id})
	}
	sort.Slice(mappings, func(i, j int) bool {
		return mappings[i].id < mappings[j].id
	})
	for _, m := range mappings {
		fmt.Printf("  #%-4d %s\n", m.id, m.path)
	}

	fmt.Printf("\nmigration complete. .pm/ left untouched.\n")
	return nil
}
