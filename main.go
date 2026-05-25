package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/sseshachala/conductai-testbed-go/internal/db"
	"github.com/sseshachala/conductai-testbed-go/internal/handlers"
	"github.com/sseshachala/conductai-testbed-go/seed"
)

func main() {
	// INTENTIONAL BUG: hardcoded admin password in source code.
	adminPassword := "admin123"
	_ = adminPassword // used later for /admin routes (not yet wired up)

	database, err := db.Open("./blog.db")
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	defer database.Close()

	if err := seed.Run(database); err != nil {
		log.Fatalf("seed failed: %v", err)
	}

	mux := http.NewServeMux()

	postsHandler := &handlers.PostsHandler{DB: database}
	commentsHandler := &handlers.CommentsHandler{DB: database}

	mux.Handle("/posts", postsHandler)
	mux.Handle("/posts/", postsHandler)
	mux.HandleFunc("/posts/{id}/comments", func(w http.ResponseWriter, r *http.Request) {
		commentsHandler.ServeHTTP(w, r)
	})

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"status":"ok"}`)
	})

	addr := ":8080"
	log.Printf("conductai-testbed-go listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
