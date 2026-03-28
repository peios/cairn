// Package api provides HTTP handlers for the cairn web board.
package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"peios.dev/cairn/internal/milestone"
	"peios.dev/cairn/internal/store"
	"peios.dev/cairn/internal/task"
)

// Handler returns an http.Handler with all API routes mounted.
func Handler(s *store.Store) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/tasks", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleListTasks(s, w, r)
		case http.MethodPost:
			handleCreateTask(s, w, r)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/tasks/", func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api/tasks/")

		if strings.HasSuffix(path, "/subtasks") {
			ref := strings.TrimSuffix(path, "/subtasks")
			if r.Method == http.MethodPost {
				handleCreateSubtask(s, w, r, ref)
			} else {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			}
			return
		}

		if strings.HasSuffix(path, "/promote") {
			ref := strings.TrimSuffix(path, "/promote")
			if r.Method == http.MethodPost {
				handlePromote(s, w, r, ref)
			} else {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			}
			return
		}

		if strings.HasSuffix(path, "/description") {
			ref := strings.TrimSuffix(path, "/description")
			if r.Method == http.MethodPut {
				handleSetDescription(s, w, r, ref)
			} else {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			}
			return
		}

		if strings.HasSuffix(path, "/order") {
			ref := strings.TrimSuffix(path, "/order")
			if r.Method == http.MethodPut {
				handleSetOrder(s, w, r, ref)
			} else {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			}
			return
		}

		// Direct task reference
		ref := path
		switch r.Method {
		case http.MethodGet:
			handleGetTask(s, w, r, ref)
		case http.MethodPatch:
			handleUpdateTask(s, w, r, ref)
		case http.MethodDelete:
			handleDeleteTask(s, w, r, ref)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/milestones", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleListMilestones(s, w, r)
		case http.MethodPost:
			handleCreateMilestone(s, w, r)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/milestones/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/api/milestones/")
		switch r.Method {
		case http.MethodPatch:
			handleUpdateMilestone(s, w, r, name)
		case http.MethodDelete:
			handleDeleteMilestone(s, w, r, name)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			handleStatus(s, w, r)
		} else {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	return mux
}

// ── JSON types ────────────────────────────────────────────────────────

type taskJSON struct {
	ID          int         `json:"id"`
	Ref         string      `json:"ref"`
	Title       string      `json:"title"`
	Status      string      `json:"status"`
	Blocked     bool        `json:"blocked"`
	Product     string      `json:"product,omitempty"`
	Source      string      `json:"source,omitempty"`
	Spec        string      `json:"spec,omitempty"`
	Milestone   string      `json:"milestone,omitempty"`
	Priority    *int        `json:"priority,omitempty"`
	Order       *int        `json:"order,omitempty"`
	Created     string      `json:"created"`
	Updated     string      `json:"updated,omitempty"`
	DependsOn   []int       `json:"depends_on,omitempty"`
	Description string      `json:"description,omitempty"`
	Children    []*taskJSON `json:"children,omitempty"`
	HasDocs     bool        `json:"has_docs,omitempty"`
}

func taskToJSON(t *task.Task) *taskJSON {
	j := &taskJSON{
		ID:          t.ID,
		Ref:         t.Ref,
		Title:       t.File.Title,
		Status:      string(t.File.Status),
		Blocked:     t.Blocked,
		Product:     t.File.Product,
		Source:      t.File.Source,
		Spec:        t.File.Spec,
		Milestone:   t.File.Milestone,
		Priority:    t.File.Priority,
		Order:       t.File.Order,
		Created:     t.File.Created,
		Updated:     t.File.Updated,
		DependsOn:   t.File.DependsOn,
		Description: t.File.Description,
		HasDocs:     t.HasDocs,
	}
	for _, c := range t.Children {
		j.Children = append(j.Children, taskToJSON(c))
	}
	return j
}

type milestoneJSON struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Order       int    `json:"order"`
	Status      string `json:"status"`
}

type statusJSON struct {
	Total   int `json:"total"`
	Todo    int `json:"todo"`
	Active  int `json:"active"`
	Blocked int `json:"blocked"`
	Done    int `json:"done"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

// ── Task handlers ─────────────────────────────────────────────────────

func handleListTasks(s *store.Store, w http.ResponseWriter, r *http.Request) {
	trees, err := s.WalkTree("")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	result := make([]*taskJSON, 0, len(trees))
	for _, t := range trees {
		result = append(result, taskToJSON(t))
	}
	writeJSON(w, http.StatusOK, result)
}

func handleGetTask(s *store.Store, w http.ResponseWriter, _ *http.Request, ref string) {
	trees, err := s.WalkTree(ref)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if len(trees) == 0 {
		http.Error(w, "task not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, taskToJSON(trees[0]))
}

func handleCreateTask(s *store.Store, w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title     string `json:"title"`
		Product   string `json:"product"`
		Source    string `json:"source"`
		Spec      string `json:"spec"`
		Milestone string `json:"milestone"`
		Priority  *int   `json:"priority"`
		DependsOn []int  `json:"depends_on"`
	}
	if err := readJSON(r, &req); err != nil {
		http.Error(w, fmt.Sprintf("invalid json: %v", err), http.StatusBadRequest)
		return
	}
	if req.Title == "" {
		http.Error(w, "title is required", http.StatusBadRequest)
		return
	}

	meta := task.Meta{
		Product:   req.Product,
		Source:    req.Source,
		Spec:      req.Spec,
		Milestone: req.Milestone,
		Priority:  req.Priority,
		DependsOn: req.DependsOn,
	}

	id, err := s.CreateTask(req.Title, meta)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]int{"id": id})
}

func handleCreateSubtask(s *store.Store, w http.ResponseWriter, r *http.Request, parentRef string) {
	var req struct {
		Title string `json:"title"`
	}
	if err := readJSON(r, &req); err != nil {
		http.Error(w, fmt.Sprintf("invalid json: %v", err), http.StatusBadRequest)
		return
	}
	if req.Title == "" {
		http.Error(w, "title is required", http.StatusBadRequest)
		return
	}

	ref, err := s.CreateSubtask(parentRef, req.Title, task.Meta{})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{"ref": ref})
}

func handleUpdateTask(s *store.Store, w http.ResponseWriter, r *http.Request, ref string) {
	var req map[string]any
	if err := readJSON(r, &req); err != nil {
		http.Error(w, fmt.Sprintf("invalid json: %v", err), http.StatusBadRequest)
		return
	}

	tf, err := s.ReadMeta(ref)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	for key, val := range req {
		switch key {
		case "title":
			if v, ok := val.(string); ok {
				tf.Title = v
			}
		case "status":
			if v, ok := val.(string); ok {
				st := task.Status(v)
				if !st.Valid() {
					http.Error(w, "invalid status", http.StatusBadRequest)
					return
				}
				tf.Status = st
			}
		case "product":
			if v, ok := val.(string); ok {
				tf.Product = v
			}
		case "source":
			if v, ok := val.(string); ok {
				tf.Source = v
			}
		case "spec":
			if v, ok := val.(string); ok {
				tf.Spec = v
			}
		case "milestone":
			if v, ok := val.(string); ok {
				tf.Milestone = v
			}
		case "priority":
			if v, ok := val.(float64); ok {
				p := int(v)
				tf.Priority = &p
			}
		case "order":
			if v, ok := val.(float64); ok {
				o := int(v)
				tf.Order = &o
			}
		case "description":
			if v, ok := val.(string); ok {
				tf.Description = v
			}
		case "depends_on":
			if arr, ok := val.([]any); ok {
				tf.DependsOn = nil
				for _, item := range arr {
					if v, ok := item.(float64); ok {
						tf.DependsOn = append(tf.DependsOn, int(v))
					}
				}
			}
		}
	}

	tf.Updated = task.Today()
	if err := s.WriteMeta(ref, tf); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func handleDeleteTask(s *store.Store, w http.ResponseWriter, _ *http.Request, ref string) {
	if err := s.RemoveTask(ref); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func handlePromote(s *store.Store, w http.ResponseWriter, _ *http.Request, ref string) {
	newID, err := s.PromoteSubtask(ref)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"id": newID})
}

func handleSetDescription(s *store.Store, w http.ResponseWriter, r *http.Request, ref string) {
	var req struct {
		Description string `json:"description"`
	}
	if err := readJSON(r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	tf, err := s.ReadMeta(ref)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	tf.Description = req.Description
	tf.Updated = task.Today()
	if err := s.WriteMeta(ref, tf); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func handleSetOrder(s *store.Store, w http.ResponseWriter, r *http.Request, ref string) {
	var req struct {
		Order int `json:"order"`
	}
	if err := readJSON(r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	tf, err := s.ReadMeta(ref)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	tf.Order = &req.Order
	tf.Updated = task.Today()
	if err := s.WriteMeta(ref, tf); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

// ── Milestone handlers ────────────────────────────────────────────────

func handleListMilestones(s *store.Store, w http.ResponseWriter, _ *http.Request) {
	ms, err := s.ReadMilestones()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	result := make([]milestoneJSON, 0, len(ms))
	for _, m := range ms {
		result = append(result, milestoneJSON{
			Name:        m.Name,
			Description: m.Description,
			Order:       m.Order,
			Status:      string(m.Status),
		})
	}
	writeJSON(w, http.StatusOK, result)
}

func handleCreateMilestone(s *store.Store, w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := readJSON(r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	if err := s.AddMilestone(req.Name, req.Description); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "created"})
}

func handleUpdateMilestone(s *store.Store, w http.ResponseWriter, r *http.Request, name string) {
	var req map[string]any
	if err := readJSON(r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ms, err := s.ReadMilestones()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	found := false
	for i, m := range ms {
		if m.Name == name {
			found = true
			if v, ok := req["description"].(string); ok {
				ms[i].Description = v
			}
			if v, ok := req["status"].(string); ok {
				ms[i].Status = milestone.Status(v)
			}
			if v, ok := req["order"].(float64); ok {
				ms[i].Order = int(v)
			}
			break
		}
	}
	if !found {
		http.Error(w, "milestone not found", http.StatusNotFound)
		return
	}

	if err := s.WriteMilestones(ms); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func handleDeleteMilestone(s *store.Store, w http.ResponseWriter, _ *http.Request, name string) {
	if err := s.RemoveMilestone(name); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// ── Status handler ────────────────────────────────────────────────────

func handleStatus(s *store.Store, w http.ResponseWriter, _ *http.Request) {
	st := statusJSON{}
	s.Walk(func(ref string, tf task.TaskFile) error {
		if strings.Contains(ref, "/") {
			return nil // skip subtasks
		}
		st.Total++
		switch tf.Status {
		case task.StatusTodo:
			st.Todo++
		case task.StatusActive:
			st.Active++
		case task.StatusDone:
			st.Done++
		}
		bl, _ := s.IsBlocked(tf)
		if bl {
			st.Blocked++
		}
		return nil
	})
	writeJSON(w, http.StatusOK, st)
}

// IntFromRef extracts the final integer from a ref string.
func IntFromRef(ref string) int {
	parts := strings.Split(ref, "/")
	id, _ := strconv.Atoi(parts[len(parts)-1])
	return id
}
