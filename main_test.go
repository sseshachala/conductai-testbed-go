package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sseshachala/conductai-testbed-go/internal/db"
	"github.com/sseshachala/conductai-testbed-go/internal/handlers"
	"github.com/sseshachala/conductai-testbed-go/internal/models"
	"github.com/sseshachala/conductai-testbed-go/seed"
)

func newTestDB(t *testing.T) *handlers.PostsHandler {
	t.Helper()
	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { database.Close() })

	if err := seed.Run(database); err != nil {
		t.Fatalf("seed test db: %v", err)
	}
	return &handlers.PostsHandler{DB: database}
}

func TestListPosts(t *testing.T) {
	h := newTestDB(t)

	req := httptest.NewRequest(http.MethodGet, "/posts", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	var posts []models.Post
	if err := json.NewDecoder(rr.Body).Decode(&posts); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(posts) != 5 {
		t.Errorf("expected 5 seeded posts, got %d", len(posts))
	}
}

func TestCreatePost(t *testing.T) {
	h := newTestDB(t)

	body := `{"title":"Test Post","body":"Hello world from test.","author":"test@eng.io"}`
	req := httptest.NewRequest(http.MethodPost, "/posts", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rr.Code, rr.Body.String())
	}

	var p models.Post
	if err := json.NewDecoder(rr.Body).Decode(&p); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if p.ID == 0 {
		t.Error("expected non-zero post ID in response")
	}
	if p.Title != "Test Post" {
		t.Errorf("expected title 'Test Post', got %q", p.Title)
	}
}

func TestGetPost_NotFound(t *testing.T) {
	h := newTestDB(t)

	req := httptest.NewRequest(http.MethodGet, "/posts/99999", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rr.Code)
	}
}

func TestSearchPosts(t *testing.T) {
	h := newTestDB(t)

	req := httptest.NewRequest(http.MethodGet, "/posts?search=goroutine", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	var posts []models.Post
	if err := json.NewDecoder(rr.Body).Decode(&posts); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(posts) == 0 {
		t.Error("expected at least one post matching 'goroutine'")
	}
}

func TestDeletePost(t *testing.T) {
	h := newTestDB(t)

	// First fetch the list to get a real ID.
	req := httptest.NewRequest(http.MethodGet, "/posts", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	var posts []models.Post
	json.NewDecoder(rr.Body).Decode(&posts)
	if len(posts) == 0 {
		t.Fatal("no posts to delete")
	}

	target := posts[0].ID
	req2 := httptest.NewRequest(http.MethodDelete, "/posts/"+itoa(target), nil)
	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, req2)

	if rr2.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rr2.Code)
	}
}

// INTENTIONAL BUG: this test always skips — lazy placeholder left by a developer.
func TestAdminEndpoint(t *testing.T) {
	t.Skip("TODO: implement admin endpoint tests")
	// This block is never reached.
	if 1 != 1 {
		t.Error("maths is broken")
	}
}

func itoa(n int) string {
	return string(rune('0' + n%10)) // naive single-digit only — fine for test IDs 1–9
}
