// Package watch detects filesystem changes in .cairn/ for live reload.
package watch

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Watcher polls .cairn/ for changes and notifies SSE clients.
type Watcher struct {
	root     string
	interval time.Duration

	mu      sync.Mutex
	clients map[chan struct{}]struct{}
}

// New creates a watcher for the given .cairn/ root directory.
func New(root string) *Watcher {
	return &Watcher{
		root:     root,
		interval: 500 * time.Millisecond,
		clients:  make(map[chan struct{}]struct{}),
	}
}

// Subscribe returns a channel that receives a signal on each change.
// The caller must call Unsubscribe when done.
func (w *Watcher) Subscribe() chan struct{} {
	ch := make(chan struct{}, 1)
	w.mu.Lock()
	w.clients[ch] = struct{}{}
	w.mu.Unlock()
	return ch
}

// Unsubscribe removes a client channel.
func (w *Watcher) Unsubscribe(ch chan struct{}) {
	w.mu.Lock()
	delete(w.clients, ch)
	w.mu.Unlock()
}

// Start begins polling in a goroutine. Call this once.
func (w *Watcher) Start() {
	go w.poll()
}

func (w *Watcher) poll() {
	var lastMod time.Time
	for {
		time.Sleep(w.interval)
		mod := w.latestMod()
		if mod.After(lastMod) {
			lastMod = mod
			w.notify()
		}
	}
}

func (w *Watcher) notify() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for ch := range w.clients {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (w *Watcher) latestMod() time.Time {
	var latest time.Time
	tasksDir := filepath.Join(w.root, "tasks")
	filepath.Walk(tasksDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		// Skip hidden directories
		if info.IsDir() && strings.HasPrefix(info.Name(), ".") {
			return filepath.SkipDir
		}
		if info.ModTime().After(latest) {
			latest = info.ModTime()
		}
		return nil
	})

	// Also check milestones.toml
	msPath := filepath.Join(w.root, "milestones.toml")
	if info, err := os.Stat(msPath); err == nil {
		if info.ModTime().After(latest) {
			latest = info.ModTime()
		}
	}

	return latest
}
