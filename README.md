# conductai-testbed-go

A sample engineering blog API written in Go. This is a testbed for AI agents built on the [Conduct AI](https://conductai.dev) platform — it deliberately contains bugs, code smells, and a broken CI step for agents to discover and fix.

The project is intentionally scoped to look like a real internal engineering blog: standard library HTTP, pure-Go SQLite, no heavy frameworks.

---

## Tech stack

| Layer      | Choice                                           |
|------------|--------------------------------------------------|
| HTTP       | `net/http` (standard library only)              |
| Database   | `database/sql` + `modernc.org/sqlite` (no CGO)  |
| Testing    | `testing` + `net/http/httptest`                  |
| Encoding   | `encoding/json`                                  |

---

## Setup

**Requirements:** Go 1.21+

```bash
git clone https://github.com/sseshachala/conductai-testbed-go.git
cd conductai-testbed-go
go mod download
go run main.go
```

The server starts on **:8080** and seeds the SQLite database on first run.

---

## API endpoints

| Method   | Path                          | Description                             |
|----------|-------------------------------|-----------------------------------------|
| `GET`    | `/posts`                      | List all posts (supports `?search=`)    |
| `POST`   | `/posts`                      | Create a new post                       |
| `GET`    | `/posts/{id}`                 | Get a single post                       |
| `PUT`    | `/posts/{id}`                 | Update a post                           |
| `DELETE` | `/posts/{id}`                 | Delete a post                           |
| `GET`    | `/posts/{id}/comments`        | List comments on a post                 |
| `POST`   | `/posts/{id}/comments`        | Add a comment to a post                 |
| `GET`    | `/healthz`                    | Health check                            |

### Example requests

```bash
# List posts
curl http://localhost:8080/posts

# Search posts
curl "http://localhost:8080/posts?search=goroutine"

# Get a single post
curl http://localhost:8080/posts/1

# Create a post
curl -X POST http://localhost:8080/posts \
  -H "Content-Type: application/json" \
  -d '{"title":"Hello Go","body":"First post.","author":"you@eng.io"}'

# List comments
curl http://localhost:8080/posts/1/comments

# Add a comment
curl -X POST http://localhost:8080/posts/1/comments \
  -H "Content-Type: application/json" \
  -d '{"author":"you@eng.io","body":"Great post!"}'
```

---

## Running tests

```bash
go test ./...
```

---

## Known issues (intentional — for AI agent testing)

| File                              | Bug                                                            |
|-----------------------------------|----------------------------------------------------------------|
| `internal/handlers/posts.go`      | SQL injection via `fmt.Sprintf` in search query               |
| `internal/handlers/comments.go`   | Integer overflow when reading `post_id` from form values       |
| `main.go`                         | Hardcoded admin password `"admin123"` in source               |
| `main_test.go`                    | `TestAdminEndpoint` always skips — lazy `t.Skip` placeholder  |
| `.github/workflows/ci.yml`        | `staticcheck` not installed → CI fails on every push          |

---

## Project layout

```
conductai-testbed-go/
├── main.go                     # Server entry point
├── main_test.go                # Integration tests
├── go.mod / go.sum
├── internal/
│   ├── db/db.go                # Database init and migrations
│   ├── models/models.go        # Post and Comment types
│   └── handlers/
│       ├── posts.go            # Post CRUD handlers
│       └── comments.go         # Comment handlers
├── seed/seed.go                # Seed data (5 posts, 19 comments)
└── .github/workflows/ci.yml   # GitHub Actions CI
```

---

## Contributing

1. Fork the repo and create a feature branch.
2. Run `go vet ./...` and `go test ./...` before opening a PR.
3. Keep handlers thin — business logic belongs in a service layer (coming soon).
4. PRs that fix the intentional bugs listed above are welcome, but please open an issue first so we can track which agent found it.
