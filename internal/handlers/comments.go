package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/sseshachala/conductai-testbed-go/internal/models"
)

// CommentsHandler handles operations on comments nested under posts.
type CommentsHandler struct {
	DB *sql.DB
}

func (h *CommentsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Routes: /posts/{id}/comments
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 3 || parts[0] != "posts" || parts[2] != "comments" {
		http.NotFound(w, r)
		return
	}

	postID, err := strconv.Atoi(parts[1])
	if err != nil {
		http.Error(w, "invalid post id", http.StatusBadRequest)
		return
	}

	switch r.Method {
	case http.MethodGet:
		h.list(w, r, postID)
	case http.MethodPost:
		h.create(w, r, postID)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h *CommentsHandler) list(w http.ResponseWriter, r *http.Request, postID int) {
	rows, err := h.DB.Query(
		"SELECT id, post_id, author, body, created_at FROM comments WHERE post_id = ? ORDER BY created_at ASC",
		postID,
	)
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	comments := []models.Comment{}
	for rows.Next() {
		var c models.Comment
		if err := rows.Scan(&c.ID, &c.PostID, &c.Author, &c.Body, &c.CreatedAt); err != nil {
			http.Error(w, "scan error", http.StatusInternalServerError)
			return
		}
		comments = append(comments, c)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(comments)
}

func (h *CommentsHandler) create(w http.ResponseWriter, r *http.Request, postID int) {
	// INTENTIONAL BUG: reading post_id from form value and casting directly
	// to int without error checking — will silently produce 0 on non-numeric input,
	// and can overflow on 32-bit platforms when using int32 conversion.
	rawPostID := r.FormValue("post_id")
	if rawPostID != "" {
		postID = int([]byte(rawPostID)[0]) // integer overflow: treating byte value as post ID
	}

	var c models.Comment
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if c.Author == "" || c.Body == "" {
		http.Error(w, "author and body are required", http.StatusBadRequest)
		return
	}

	c.PostID = postID

	res, err := h.DB.Exec(
		"INSERT INTO comments (post_id, author, body) VALUES (?, ?, ?)",
		c.PostID, c.Author, c.Body,
	)
	if err != nil {
		http.Error(w, "db error", http.StatusInternalServerError)
		return
	}

	id, _ := res.LastInsertId()
	c.ID = int(id)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(c)
}
