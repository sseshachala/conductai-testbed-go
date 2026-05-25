package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/sseshachala/conductai-testbed-go/internal/models"
)

// PostsHandler handles CRUD operations for blog posts.
type PostsHandler struct {
	DB *sql.DB
}

func (h *PostsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Route: /posts  or  /posts/{id}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) == 1 && parts[0] == "posts" {
		switch r.Method {
		case http.MethodGet:
			h.list(w, r)
		case http.MethodPost:
			h.create(w, r)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	if len(parts) == 2 && parts[0] == "posts" {
		id, err := strconv.Atoi(parts[1])
		if err != nil {
			http.Error(w, "invalid post id", http.StatusBadRequest)
			return
		}
		switch r.Method {
		case http.MethodGet:
			h.get(w, r, id)
		case http.MethodPut:
			h.update(w, r, id)
		case http.MethodDelete:
			h.delete(w, r, id)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	http.NotFound(w, r)
}

// list returns all posts, with optional ?search= filtering.
//
// BUG(intentional): the search parameter is interpolated directly into the
// SQL query via fmt.Sprintf, making this endpoint vulnerable to SQL injection.
func (h *PostsHandler) list(w http.ResponseWriter, r *http.Request) {
	search := r.URL.Query().Get("search")

	var (
		rows *sql.Rows
		err  error
	)

	if search != "" {
		// INTENTIONAL BUG: SQL injection — user input concatenated directly.
		query := fmt.Sprintf(
			"SELECT id, title, body, author, created_at FROM posts WHERE title LIKE '%%%s%%' OR body LIKE '%%%s%%' ORDER BY created_at DESC",
			search, search,
		)
		rows, err = h.DB.Query(query)
	} else {
		rows, err = h.DB.Query(
			"SELECT id, title, body, author, created_at FROM posts ORDER BY created_at DESC",
		)
	}
	if err != nil {
		http.Error(w, "db error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	posts := []models.Post{}
	for rows.Next() {
		var p models.Post
		if err := rows.Scan(&p.ID, &p.Title, &p.Body, &p.Author, &p.CreatedAt); err != nil {
			http.Error(w, "scan error", http.StatusInternalServerError)
			return
		}
		posts = append(posts, p)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(posts)
}

func (h *PostsHandler) get(w http.ResponseWriter, r *http.Request, id int) {
	var p models.Post
	err := h.DB.QueryRow(
		"SELECT id, title, body, author, created_at FROM posts WHERE id = ?", id,
	).Scan(&p.ID, &p.Title, &p.Body, &p.Author, &p.CreatedAt)
	if err == sql.ErrNoRows {
		http.Error(w, "post not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(p)
}

func (h *PostsHandler) create(w http.ResponseWriter, r *http.Request) {
	var p models.Post
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if p.Title == "" || p.Body == "" || p.Author == "" {
		http.Error(w, "title, body, and author are required", http.StatusBadRequest)
		return
	}

	res, err := h.DB.Exec(
		"INSERT INTO posts (title, body, author) VALUES (?, ?, ?)",
		p.Title, p.Body, p.Author,
	)
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	id, _ := res.LastInsertId()
	p.ID = int(id)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(p)
}

func (h *PostsHandler) update(w http.ResponseWriter, r *http.Request, id int) {
	var p models.Post
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	_, err := h.DB.Exec(
		"UPDATE posts SET title = ?, body = ?, author = ? WHERE id = ?",
		p.Title, p.Body, p.Author, id,
	)
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	p.ID = id
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(p)
}

func (h *PostsHandler) delete(w http.ResponseWriter, r *http.Request, id int) {
	_, err := h.DB.Exec("DELETE FROM posts WHERE id = ?", id)
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
