// Package cmd implements the cairn CLI.
package cmd

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"

	"peios.dev/cairn/internal/milestone"
	"peios.dev/cairn/internal/store"
	"peios.dev/cairn/internal/task"
)

var usage = `usage: cairn <command> [args]

task commands:
  init                              create .cairn/ in current directory
  add "title" [flags]               create global task (prints ID)
  add <id> "title" [flags]          create subtask
  show <ref>                        show task detail
  list [filters]                    list tasks
  set <ref> <key> <value>           update a field
  describe <ref>                    set description (stdin or $EDITOR)
  start <ref>                       todo → active
  complete <ref>                    → done, report unblocked tasks
  reopen <ref>                      → todo
  block <ref> --on <id> ["reason"]  add dependency
  unblock <ref> --from <id>         remove dependency
  promote <ref>                     subtask → global task
  rm <ref>                          delete task
  status                            overview counts
  next                              actionable tasks
  deps <ref>                        show dependencies
  log                               recently updated tasks

milestone commands:
  milestone list                    list milestones
  milestone add "name" ["desc"]     create milestone
  milestone close "name"            close milestone
  milestone rm "name"               delete milestone
  milestone show "name"             milestone detail

server:
  serve [--port 3000]               start web board
`

// Run is the CLI entry point.
func Run(args []string) error {
	if len(args) == 0 {
		fmt.Print(usage)
		return nil
	}

	cmd := args[0]
	rest := args[1:]

	switch cmd {
	case "init":
		return cmdInit()
	case "add":
		return cmdAdd(rest)
	case "show":
		return cmdShow(rest)
	case "list":
		return cmdList(rest)
	case "set":
		return cmdSet(rest)
	case "describe":
		return cmdDescribe(rest)
	case "start":
		return cmdSetStatus(rest, task.StatusActive)
	case "complete":
		return cmdComplete(rest)
	case "reopen":
		return cmdSetStatus(rest, task.StatusTodo)
	case "block":
		return cmdBlock(rest)
	case "unblock":
		return cmdUnblock(rest)
	case "promote":
		return cmdPromote(rest)
	case "rm":
		return cmdRm(rest)
	case "status":
		return cmdStatus()
	case "next":
		return cmdNext()
	case "deps":
		return cmdDeps(rest)
	case "log":
		return cmdLog()
	case "milestone":
		return cmdMilestone(rest)
	case "serve":
		return cmdServe(rest)
	case "migrate":
		return cmdMigrate(rest)
	case "help", "--help", "-h":
		fmt.Print(usage)
		return nil
	default:
		return fmt.Errorf("unknown command: %s", cmd)
	}
}

func mustStore() (*store.Store, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return store.Find(cwd)
}

// ── init ──────────────────────────────────────────────────────────────

func cmdInit() error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	if _, err := store.Init(cwd); err != nil {
		return err
	}
	fmt.Println("initialized .cairn/")
	return nil
}

// ── add ───────────────────────────────────────────────────────────────

func cmdAdd(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: cairn add [parent-id] \"title\" [flags]")
	}

	s, err := mustStore()
	if err != nil {
		return err
	}

	// Determine if first arg is a parent ref (integer or x/y) or a title
	var parentRef string
	var titleStart int

	if _, err := strconv.Atoi(args[0]); err == nil && len(args) > 1 {
		// First arg is a number and there's more — treat as parent
		parentRef = args[0]
		titleStart = 1
	} else if strings.Contains(args[0], "/") && len(args) > 1 {
		// First arg contains "/" — subtask ref
		parentRef = args[0]
		titleStart = 1
	} else {
		titleStart = 0
	}

	// Parse remaining args for title and flags
	var titleParts []string
	var meta task.Meta

	for i := titleStart; i < len(args); i++ {
		switch args[i] {
		case "--product":
			if i+1 >= len(args) {
				return fmt.Errorf("--product requires a value")
			}
			i++
			meta.Product = args[i]
		case "--source":
			if i+1 >= len(args) {
				return fmt.Errorf("--source requires a value")
			}
			i++
			meta.Source = args[i]
		case "--spec":
			if i+1 >= len(args) {
				return fmt.Errorf("--spec requires a value")
			}
			i++
			meta.Spec = args[i]
		case "--milestone":
			if i+1 >= len(args) {
				return fmt.Errorf("--milestone requires a value")
			}
			i++
			meta.Milestone = args[i]
		case "--priority":
			if i+1 >= len(args) {
				return fmt.Errorf("--priority requires a value")
			}
			i++
			p, err := strconv.Atoi(args[i])
			if err != nil {
				return fmt.Errorf("priority must be an integer: %s", args[i])
			}
			meta.Priority = &p
		case "--depends-on":
			if i+1 >= len(args) {
				return fmt.Errorf("--depends-on requires a value")
			}
			i++
			for _, s := range strings.Split(args[i], ",") {
				d, err := strconv.Atoi(strings.TrimSpace(s))
				if err != nil {
					return fmt.Errorf("depends-on must be comma-separated integers: %s", args[i])
				}
				meta.DependsOn = append(meta.DependsOn, d)
			}
		default:
			titleParts = append(titleParts, args[i])
		}
	}

	if len(titleParts) == 0 {
		return fmt.Errorf("title is required")
	}
	title := strings.Join(titleParts, " ")

	if parentRef != "" {
		ref, err := s.CreateSubtask(parentRef, title, meta)
		if err != nil {
			return err
		}
		fmt.Printf("created %s\n", ref)
	} else {
		id, err := s.CreateTask(title, meta)
		if err != nil {
			return err
		}
		fmt.Printf("created #%d\n", id)
	}
	return nil
}

// ── show ──────────────────────────────────────────────────────────────

func cmdShow(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: cairn show <ref>")
	}
	s, err := mustStore()
	if err != nil {
		return err
	}

	ref := args[0]
	tf, err := s.ReadMeta(ref)
	if err != nil {
		return err
	}

	blocked, _ := s.IsBlocked(tf)
	displayStatus := string(tf.Status)
	if blocked {
		displayStatus = "blocked"
	}

	fmt.Printf("ref:     %s\n", ref)
	fmt.Printf("title:   %s\n", tf.Title)
	fmt.Printf("status:  %s\n", displayStatus)
	if tf.Product != "" {
		fmt.Printf("product: %s\n", tf.Product)
	}
	if tf.Source != "" {
		fmt.Printf("source:  %s\n", tf.Source)
	}
	if tf.Spec != "" {
		fmt.Printf("spec:    %s\n", tf.Spec)
	}
	if tf.Milestone != "" {
		fmt.Printf("milestone: %s\n", tf.Milestone)
	}
	if tf.Priority != nil {
		fmt.Printf("priority: %d\n", *tf.Priority)
	}
	fmt.Printf("created: %s\n", tf.Created)
	if tf.Updated != "" {
		fmt.Printf("updated: %s\n", tf.Updated)
	}
	if len(tf.DependsOn) > 0 {
		deps := make([]string, len(tf.DependsOn))
		for i, d := range tf.DependsOn {
			deps[i] = fmt.Sprintf("#%d", d)
		}
		fmt.Printf("depends: %s\n", strings.Join(deps, ", "))
	}
	if tf.Description != "" {
		fmt.Println("description:")
		for _, line := range strings.Split(strings.TrimSpace(tf.Description), "\n") {
			fmt.Printf("  %s\n", line)
		}
	}

	// Show docs
	docsDir, _ := s.DocsDir(ref)
	if entries, err := os.ReadDir(docsDir); err == nil && len(entries) > 0 {
		fmt.Println("docs:")
		for _, e := range entries {
			fmt.Printf("  %s\n", e.Name())
		}
	}

	// Show subtasks
	subDir, _ := s.SubtasksDir(ref)
	if entries, err := os.ReadDir(subDir); err == nil {
		var subtasks []string
		for _, e := range entries {
			if e.IsDir() {
				subRef := ref + "/" + e.Name()
				if stf, err := s.ReadMeta(subRef); err == nil {
					icon := statusIcon(stf.Status)
					bl, _ := s.IsBlocked(stf)
					if bl {
						icon = "[!]"
					}
					subtasks = append(subtasks, fmt.Sprintf("  %s %s [%s]", icon, stf.Title, subRef))
				}
			}
		}
		if len(subtasks) > 0 {
			fmt.Println("subtasks:")
			for _, st := range subtasks {
				fmt.Println(st)
			}
		}
	}

	return nil
}

// ── list ──────────────────────────────────────────────────────────────

func cmdList(args []string) error {
	s, err := mustStore()
	if err != nil {
		return err
	}

	var f store.ListFilter
	f.TopLevel = true // default to global tasks only

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--status":
			if i+1 >= len(args) {
				return fmt.Errorf("--status requires a value")
			}
			i++
			f.Status = task.Status(args[i])
		case "--product":
			if i+1 >= len(args) {
				return fmt.Errorf("--product requires a value")
			}
			i++
			f.Product = args[i]
		case "--milestone":
			if i+1 >= len(args) {
				return fmt.Errorf("--milestone requires a value")
			}
			i++
			f.Milestone = args[i]
		case "--unblocked":
			f.Unblocked = true
		case "--blocked":
			f.Blocked = true
		case "--all":
			f.TopLevel = false
		}
	}

	tasks, err := s.ListFiltered(f)
	if err != nil {
		return err
	}

	for _, t := range tasks {
		icon := statusIcon(t.File.Status)
		if t.Blocked {
			icon = "[!]"
		}
		extra := ""
		if t.File.Product != "" {
			extra += fmt.Sprintf(" {%s}", t.File.Product)
		}
		if t.File.Milestone != "" {
			extra += fmt.Sprintf(" [%s]", t.File.Milestone)
		}
		if t.File.Priority != nil {
			extra += fmt.Sprintf(" P%d", *t.File.Priority)
		}
		fmt.Printf("%s #%d %s%s\n", icon, t.ID, t.File.Title, extra)
	}

	return nil
}

// ── set ───────────────────────────────────────────────────────────────

func cmdSet(args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: cairn set <ref> <key> <value>")
	}
	s, err := mustStore()
	if err != nil {
		return err
	}

	ref := args[0]
	key := args[1]
	value := strings.Join(args[2:], " ")

	tf, err := s.ReadMeta(ref)
	if err != nil {
		return err
	}

	switch key {
	case "title":
		tf.Title = value
	case "status":
		st := task.Status(value)
		if !st.Valid() {
			return fmt.Errorf("invalid status: %s (valid: todo, active, done)", value)
		}
		tf.Status = st
	case "description":
		tf.Description = value
	case "product":
		tf.Product = value
	case "source":
		tf.Source = value
	case "spec":
		tf.Spec = value
	case "milestone":
		tf.Milestone = value
	case "priority":
		p, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("priority must be an integer: %s", value)
		}
		tf.Priority = &p
	case "order":
		o, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("order must be an integer: %s", value)
		}
		tf.Order = &o
	default:
		return fmt.Errorf("unknown key: %s (valid: title, status, description, product, source, spec, milestone, priority, order)", key)
	}

	tf.Updated = task.Today()
	if err := s.WriteMeta(ref, tf); err != nil {
		return err
	}
	fmt.Printf("%s.%s = %s\n", ref, key, value)
	return nil
}

// ── describe ──────────────────────────────────────────────────────────

func cmdDescribe(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: cairn describe <ref>")
	}
	s, err := mustStore()
	if err != nil {
		return err
	}

	ref := args[0]
	tf, err := s.ReadMeta(ref)
	if err != nil {
		return err
	}

	var desc string

	fi, _ := os.Stdin.Stat()
	if (fi.Mode() & os.ModeCharDevice) == 0 {
		// Stdin is piped — read from it
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return fmt.Errorf("reading stdin: %w", err)
		}
		desc = string(data)
	} else {
		// Interactive — open $EDITOR
		editor := os.Getenv("EDITOR")
		if editor == "" {
			editor = "vi"
		}

		tmpFile, err := os.CreateTemp("", "cairn-describe-*.md")
		if err != nil {
			return fmt.Errorf("creating temp file: %w", err)
		}
		defer os.Remove(tmpFile.Name())

		if tf.Description != "" {
			tmpFile.WriteString(tf.Description)
		}
		tmpFile.Close()

		c := exec.Command(editor, tmpFile.Name())
		c.Stdin = os.Stdin
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return fmt.Errorf("editor: %w", err)
		}

		data, err := os.ReadFile(tmpFile.Name())
		if err != nil {
			return fmt.Errorf("reading temp file: %w", err)
		}
		desc = string(data)
	}

	tf.Description = strings.TrimRight(desc, "\n")
	tf.Updated = task.Today()
	if err := s.WriteMeta(ref, tf); err != nil {
		return err
	}
	fmt.Printf("updated %s description\n", ref)
	return nil
}

// ── start / reopen ────────────────────────────────────────────────────

func cmdSetStatus(args []string, status task.Status) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: cairn %s <ref>", status)
	}
	s, err := mustStore()
	if err != nil {
		return err
	}

	ref := args[0]
	tf, err := s.ReadMeta(ref)
	if err != nil {
		return err
	}
	tf.Status = status
	tf.Updated = task.Today()
	if err := s.WriteMeta(ref, tf); err != nil {
		return err
	}
	fmt.Printf("%s → %s\n", ref, status)
	return nil
}

// ── complete ──────────────────────────────────────────────────────────

func cmdComplete(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: cairn complete <ref>")
	}
	s, err := mustStore()
	if err != nil {
		return err
	}

	ref := args[0]
	tf, err := s.ReadMeta(ref)
	if err != nil {
		return err
	}
	tf.Status = task.StatusDone
	tf.Updated = task.Today()
	if err := s.WriteMeta(ref, tf); err != nil {
		return err
	}
	fmt.Printf("%s → done\n", ref)

	// Auto-unblock: find tasks that depend on this one
	if isTopLevel(ref) {
		id := refID(ref)
		dependents, err := s.FindDependents(id)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: could not scan dependents: %v\n", err)
			return nil
		}
		for _, depRef := range dependents {
			dtf, err := s.ReadMeta(depRef)
			if err != nil {
				continue
			}
			blocked, _ := s.IsBlocked(dtf)
			if !blocked {
				fmt.Printf("  unblocked %s\n", depRef)
			}
		}
	}

	return nil
}

// ── block ─────────────────────────────────────────────────────────────

func cmdBlock(args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: cairn block <ref> --on <id> [\"reason\"]")
	}
	s, err := mustStore()
	if err != nil {
		return err
	}

	ref := args[0]
	var onID int
	var reason string

	for i := 1; i < len(args); i++ {
		if args[i] == "--on" && i+1 < len(args) {
			i++
			id, err := strconv.Atoi(args[i])
			if err != nil {
				return fmt.Errorf("--on requires an integer ID: %s", args[i])
			}
			onID = id
		} else {
			reason = strings.Join(args[i:], " ")
			break
		}
	}
	if onID == 0 {
		return fmt.Errorf("--on is required")
	}

	tf, err := s.ReadMeta(ref)
	if err != nil {
		return err
	}

	// Don't add duplicate
	found := false
	for _, d := range tf.DependsOn {
		if d == onID {
			found = true
			break
		}
	}
	if !found {
		tf.DependsOn = append(tf.DependsOn, onID)
	}

	if reason != "" {
		if tf.Description == "" {
			tf.Description = reason
		} else {
			tf.Description = tf.Description + "\n" + reason
		}
	}

	tf.Updated = task.Today()
	if err := s.WriteMeta(ref, tf); err != nil {
		return err
	}
	fmt.Printf("%s blocked on #%d\n", ref, onID)
	return nil
}

// ── unblock ───────────────────────────────────────────────────────────

func cmdUnblock(args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: cairn unblock <ref> --from <id>")
	}
	s, err := mustStore()
	if err != nil {
		return err
	}

	ref := args[0]
	var fromID int

	for i := 1; i < len(args); i++ {
		if args[i] == "--from" && i+1 < len(args) {
			i++
			id, err := strconv.Atoi(args[i])
			if err != nil {
				return fmt.Errorf("--from requires an integer ID: %s", args[i])
			}
			fromID = id
		}
	}
	if fromID == 0 {
		return fmt.Errorf("--from is required")
	}

	tf, err := s.ReadMeta(ref)
	if err != nil {
		return err
	}

	var remaining []int
	for _, d := range tf.DependsOn {
		if d != fromID {
			remaining = append(remaining, d)
		}
	}
	tf.DependsOn = remaining
	tf.Updated = task.Today()

	if err := s.WriteMeta(ref, tf); err != nil {
		return err
	}
	fmt.Printf("%s unblocked from #%d\n", ref, fromID)
	return nil
}

// ── promote ───────────────────────────────────────────────────────────

func cmdPromote(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: cairn promote <ref>")
	}
	s, err := mustStore()
	if err != nil {
		return err
	}

	ref := args[0]
	newID, err := s.PromoteSubtask(ref)
	if err != nil {
		return err
	}
	fmt.Printf("promoted %s → #%d\n", ref, newID)
	return nil
}

// ── rm ────────────────────────────────────────────────────────────────

func cmdRm(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: cairn rm <ref>")
	}
	s, err := mustStore()
	if err != nil {
		return err
	}

	ref := args[0]
	if err := s.RemoveTask(ref); err != nil {
		return err
	}
	fmt.Printf("removed %s\n", ref)
	return nil
}

// ── status ────────────────────────────────────────────────────────────

func cmdStatus() error {
	s, err := mustStore()
	if err != nil {
		return err
	}

	counts := map[string]int{}
	total := 0
	blocked := 0

	s.Walk(func(ref string, tf task.TaskFile) error {
		counts[string(tf.Status)]++
		total++
		bl, _ := s.IsBlocked(tf)
		if bl {
			blocked++
		}
		return nil
	})

	fmt.Printf("total:   %d\n", total)
	fmt.Printf("  todo:    %d\n", counts["todo"])
	fmt.Printf("  active:  %d\n", counts["active"])
	fmt.Printf("  blocked: %d\n", blocked)
	fmt.Printf("  done:    %d\n", counts["done"])
	return nil
}

// ── next ──────────────────────────────────────────────────────────────

func cmdNext() error {
	s, err := mustStore()
	if err != nil {
		return err
	}

	tasks, err := s.ListFiltered(store.ListFilter{
		Unblocked: true,
		TopLevel:  true,
	})
	if err != nil {
		return err
	}

	if len(tasks) == 0 {
		fmt.Println("no actionable tasks")
		return nil
	}

	for _, t := range tasks {
		icon := statusIcon(t.File.Status)
		extra := ""
		if t.File.Milestone != "" {
			extra += fmt.Sprintf(" [%s]", t.File.Milestone)
		}
		if t.File.Priority != nil {
			extra += fmt.Sprintf(" P%d", *t.File.Priority)
		}
		fmt.Printf("%s #%d %s%s\n", icon, t.ID, t.File.Title, extra)
	}
	return nil
}

// ── deps ──────────────────────────────────────────────────────────────

func cmdDeps(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: cairn deps <ref>")
	}
	s, err := mustStore()
	if err != nil {
		return err
	}

	ref := args[0]
	tf, err := s.ReadMeta(ref)
	if err != nil {
		return err
	}

	// Show what this task depends on
	if len(tf.DependsOn) > 0 {
		fmt.Println("depends on:")
		for _, depID := range tf.DependsOn {
			depRef := strconv.Itoa(depID)
			dtf, err := s.ReadMeta(depRef)
			if err != nil {
				fmt.Printf("  #%d (not found)\n", depID)
				continue
			}
			icon := statusIcon(dtf.Status)
			fmt.Printf("  %s #%d %s\n", icon, depID, dtf.Title)
		}
	}

	// Show what depends on this task
	if isTopLevel(ref) {
		id := refID(ref)
		dependents, err := s.FindDependents(id)
		if err != nil {
			return err
		}
		if len(dependents) > 0 {
			fmt.Println("depended on by:")
			for _, depRef := range dependents {
				dtf, err := s.ReadMeta(depRef)
				if err != nil {
					continue
				}
				icon := statusIcon(dtf.Status)
				bl, _ := s.IsBlocked(dtf)
				if bl {
					icon = "[!]"
				}
				fmt.Printf("  %s #%s %s\n", icon, depRef, dtf.Title)
			}
		}
	}

	return nil
}

// ── log ───────────────────────────────────────────────────────────────

func cmdLog() error {
	s, err := mustStore()
	if err != nil {
		return err
	}

	type entry struct {
		ref     string
		tf      task.TaskFile
		sortKey string
	}
	var entries []entry

	s.Walk(func(ref string, tf task.TaskFile) error {
		key := tf.Updated
		if key == "" {
			key = tf.Created
		}
		entries = append(entries, entry{ref, tf, key})
		return nil
	})

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].sortKey > entries[j].sortKey // newest first
	})

	limit := 20
	if len(entries) < limit {
		limit = len(entries)
	}

	for _, e := range entries[:limit] {
		icon := statusIcon(e.tf.Status)
		fmt.Printf("%s %s #%s %s\n", e.sortKey, icon, e.ref, e.tf.Title)
	}
	return nil
}

// ── milestone ─────────────────────────────────────────────────────────

func cmdMilestone(args []string) error {
	if len(args) == 0 {
		return cmdMilestoneList()
	}

	switch args[0] {
	case "list":
		return cmdMilestoneList()
	case "add":
		if len(args) < 2 {
			return fmt.Errorf("usage: cairn milestone add \"name\" [\"description\"]")
		}
		name := args[1]
		desc := ""
		if len(args) > 2 {
			desc = strings.Join(args[2:], " ")
		}
		s, err := mustStore()
		if err != nil {
			return err
		}
		if err := s.AddMilestone(name, desc); err != nil {
			return err
		}
		fmt.Printf("added milestone: %s\n", name)
		return nil
	case "close":
		if len(args) < 2 {
			return fmt.Errorf("usage: cairn milestone close \"name\"")
		}
		s, err := mustStore()
		if err != nil {
			return err
		}
		if err := s.CloseMilestone(args[1]); err != nil {
			return err
		}
		fmt.Printf("closed milestone: %s\n", args[1])
		return nil
	case "rm":
		if len(args) < 2 {
			return fmt.Errorf("usage: cairn milestone rm \"name\"")
		}
		s, err := mustStore()
		if err != nil {
			return err
		}
		if err := s.RemoveMilestone(args[1]); err != nil {
			return err
		}
		fmt.Printf("removed milestone: %s\n", args[1])
		return nil
	case "show":
		if len(args) < 2 {
			return fmt.Errorf("usage: cairn milestone show \"name\"")
		}
		return cmdMilestoneShow(args[1])
	default:
		return fmt.Errorf("unknown milestone subcommand: %s (list, add, close, rm, show)", args[0])
	}
}

func cmdMilestoneList() error {
	s, err := mustStore()
	if err != nil {
		return err
	}

	ms, err := s.ReadMilestones()
	if err != nil {
		return err
	}

	if len(ms) == 0 {
		fmt.Println("no milestones defined")
		return nil
	}

	// Count tasks per milestone
	counts := map[string]struct{ total, done, blocked int }{}
	s.Walk(func(ref string, tf task.TaskFile) error {
		if tf.Milestone != "" {
			c := counts[tf.Milestone]
			c.total++
			if tf.Status == task.StatusDone {
				c.done++
			}
			bl, _ := s.IsBlocked(tf)
			if bl {
				c.blocked++
			}
			counts[tf.Milestone] = c
		}
		return nil
	})

	for _, m := range ms {
		c := counts[m.Name]
		status := ""
		if m.Status == milestone.StatusClosed {
			status = " (closed)"
		}
		desc := ""
		if m.Description != "" {
			desc = " — " + m.Description
		}
		fmt.Printf("  %d. %s (%d tasks, %d done, %d blocked)%s%s\n",
			m.Order, m.Name, c.total, c.done, c.blocked, status, desc)
	}
	return nil
}

func cmdMilestoneShow(name string) error {
	s, err := mustStore()
	if err != nil {
		return err
	}

	tasks, err := s.ListFiltered(store.ListFilter{
		Milestone: name,
		TopLevel:  true,
	})
	if err != nil {
		return err
	}

	if len(tasks) == 0 {
		fmt.Printf("no tasks in milestone: %s\n", name)
		return nil
	}

	total, done, blocked, actionable := 0, 0, 0, 0
	for _, t := range tasks {
		total++
		if t.File.Status == task.StatusDone {
			done++
		}
		if t.Blocked {
			blocked++
		}
		if !t.Blocked && t.File.Status != task.StatusDone {
			actionable++
		}
	}
	fmt.Printf("%s: %d tasks, %d done, %d blocked, %d actionable\n\n", name, total, done, blocked, actionable)

	for _, t := range tasks {
		icon := statusIcon(t.File.Status)
		if t.Blocked {
			icon = "[!]"
		}
		extra := ""
		if t.File.Priority != nil {
			extra += fmt.Sprintf(" P%d", *t.File.Priority)
		}
		fmt.Printf("  %s #%d %s%s\n", icon, t.ID, t.File.Title, extra)
	}
	return nil
}

// ── helpers ───────────────────────────────────────────────────────────

func statusIcon(s task.Status) string {
	switch s {
	case task.StatusTodo:
		return "[ ]"
	case task.StatusActive:
		return "[~]"
	case task.StatusDone:
		return "[+]"
	default:
		return "[?]"
	}
}

func isTopLevel(ref string) bool {
	return !strings.Contains(ref, "/")
}

func refID(ref string) int {
	parts := strings.Split(ref, "/")
	id, _ := strconv.Atoi(parts[len(parts)-1])
	return id
}
