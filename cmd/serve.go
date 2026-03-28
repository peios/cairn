package cmd

import (
	"fmt"
	"net/http"

	"peios.dev/cairn/internal/api"
	"peios.dev/cairn/internal/watch"
	"peios.dev/cairn/web"
)

func cmdServe(args []string) error {
	port := "3000"
	for i := 0; i < len(args); i++ {
		if args[i] == "--port" && i+1 < len(args) {
			port = args[i+1]
			i++
		}
	}

	s, err := mustStore()
	if err != nil {
		return err
	}

	watcher := watch.New(s.Root)
	watcher.Start()

	mux := http.NewServeMux()

	// Mount API
	apiHandler := api.Handler(s)
	mux.Handle("/api/", apiHandler)

	// SSE endpoint
	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming not supported", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		ch := watcher.Subscribe()
		defer watcher.Unsubscribe(ch)

		for {
			select {
			case <-ch:
				fmt.Fprintf(w, "data: changed\n\n")
				flusher.Flush()
			case <-r.Context().Done():
				return
			}
		}
	})

	// Web assets
	mux.HandleFunc("/app.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		w.Write([]byte(web.AppJS))
	})
	mux.HandleFunc("/style.css", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		w.Write([]byte(web.StyleCSS))
	})

	// Board HTML
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(web.IndexHTML))
	})

	fmt.Printf("cairn board → http://localhost:%s\n", port)
	return http.ListenAndServe(":"+port, mux)
}
