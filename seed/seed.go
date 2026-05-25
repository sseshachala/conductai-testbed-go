package seed

import (
	"database/sql"
	"fmt"
	"log"
)

type post struct {
	title  string
	body   string
	author string
}

type comment struct {
	postTitle string
	author    string
	body      string
}

var posts = []post{
	{
		title:  "How Go's concurrency model changed the way we think about services",
		author: "alex@eng.io",
		body: `When we first adopted Go three years ago, our team was coming from a Python background
where concurrency meant either threading (painful) or asyncio (beautiful but steep).
Go's goroutines felt like a trick at first — "these can't really be that cheap," we thought.

We were wrong.

Our first real test was a fan-out aggregator: one incoming request that needed to call
seven downstream services in parallel and merge the results. In Python we'd reached for
asyncio.gather. In Go we wrote something like:

    results := make(chan Result, len(services))
    for _, svc := range services {
        go func(s Service) {
            results <- s.Fetch(ctx)
        }(svc)
    }

The goroutine-per-call pattern turned out to be the right default 90% of the time.
The Go runtime schedules thousands of goroutines onto a handful of OS threads, so
the cost of spawning one is measured in microseconds, not milliseconds.

Channels changed how we reason about data flow. Instead of shared mutable state
protected by locks, we started thinking in pipelines: producers send, consumers receive,
and the channel itself becomes the synchronisation point. Our pipeline for processing
webhook events went from 300 lines of Python with three separate mutex guards to
180 lines of Go with zero explicit locks.

The one thing that tripped us up early: forgetting to drain channels before exiting.
We had a goroutine leak in production for two weeks because a background worker was
blocked sending to an unbuffered channel whose reader had already returned. 'go vet'
didn't catch it. We now run goleak in our test suite to catch exactly this.

Takeaway: goroutines are cheap, but they're not free. Model your concurrency explicitly,
prefer channels over shared memory, and always think about who closes the channel.`,
	},
	{
		title:  "From 500ms to 12ms: profiling and optimizing our Go API",
		author: "jess@eng.io",
		body: `Six months ago our p99 latency on the /feed endpoint was sitting at 480–520ms.
Users were starting to notice. This is the story of how we got it to 12ms.

**Step 1: actually profile it**

We'd been guessing at the bottleneck (spoiler: we were wrong). Adding pprof was
three lines:

    import _ "net/http/pprof"
    // in main:
    go http.ListenAndServe(":6060", nil)

Then under load we captured a 30-second CPU profile:

    go tool pprof http://localhost:6060/debug/pprof/profile?seconds=30

The flame graph immediately showed 63% of CPU time inside encoding/json.Marshal,
specifically inside our Post struct which had 40 fields — most of them empty for
any given request. We were serialising the full struct every time.

**Step 2: selective field projection**

We introduced a lightweight view struct with only the eight fields the feed endpoint
actually needed. Allocation dropped from 8 KB per request to 900 bytes.

**Step 3: the real villain — N+1 queries**

CPU was better, but latency was still 210ms. Switching to the heap profile revealed
something we should have caught in code review: for each of the 25 posts on a page,
we were issuing a separate SELECT to fetch the author's avatar URL. 25 queries per
request, each taking ~8ms over our internal network.

One JOIN fixed it. Latency dropped to 40ms.

**Step 4: response caching with singleflight**

The feed is the same for every user within a 5-second window. We wrapped the DB
call in golang.org/x/sync/singleflight so that 200 concurrent requests for the
same feed key collapse into a single DB round-trip. That brought us to 12ms p99.

Lessons:
- Guess last, profile first.
- JSON serialisation at scale is surprisingly expensive.
- N+1 queries hide in plain sight; grep your handlers for loops that call DB methods.
- singleflight is underused and should be in every Go developer's toolkit.`,
	},
	{
		title:  "Error handling in Go: patterns we've settled on after 3 years",
		author: "alex@eng.io",
		body: `Go's error handling is the feature newcomers complain about most and experienced
Go developers defend most fiercely. After three years and a production codebase of
~80k lines, here's where we've landed.

**Wrap with context, always**

The bare "return err" is almost always wrong at anything above the lowest layer.
We use fmt.Errorf with %w:

    if err := db.QueryRow(q, id).Scan(&post); err != nil {
        return nil, fmt.Errorf("get post %d: %w", id, err)
    }

This means a caller can do errors.Is(err, sql.ErrNoRows) to inspect the root cause
while still getting a human-readable chain at the log boundary.

**Sentinel errors for domain boundaries**

At the handler layer we define package-level sentinel errors:

    var ErrNotFound = errors.New("not found")
    var ErrForbidden = errors.New("forbidden")

Handlers check errors.Is() and map to HTTP status codes in one place, rather than
spreading status-code logic across the codebase.

**Custom error types for structured data**

When a caller needs more than a boolean match — for example, which field failed
validation — we use a concrete type implementing the error interface:

    type ValidationError struct {
        Field   string
        Message string
    }
    func (e *ValidationError) Error() string {
        return fmt.Sprintf("validation failed on %s: %s", e.Field, e.Message)
    }

The caller unwraps with errors.As():

    var ve *ValidationError
    if errors.As(err, &ve) {
        w.Header().Set("X-Failed-Field", ve.Field)
    }

**What we stopped doing**

- panic/recover for control flow (it leaks goroutine state and confuses pprof)
- github.com/pkg/errors (redundant since Go 1.13 added %w)
- Returning -1 or empty string to signal "no result" (use the error return)

The pattern is verbose, but it's explicit. After three years we've never spent an
afternoon debugging "which layer swallowed the real error."`,
	},
	{
		title:  "Why we rewrote our Python service in Go",
		author: "tom@eng.io",
		body: `This is an honest account, not a "Go is always better" post. Our webhook-delivery
service started as 1,200 lines of Python 3.10 using FastAPI and was doing fine —
until it wasn't.

**Why we looked at Go**

At around 3,000 webhooks/minute we started seeing CPU saturation on our Python
workers. Python's GIL means CPU-bound work doesn't scale across cores the way you'd
hope. We were running eight worker processes per host to work around it, burning
memory on duplicated interpreter state.

More painfully: our memory footprint was creeping up 2% per hour. Not a classic
leak — more like reference cycles that the cyclic GC hadn't collected yet. Every
48 hours we'd rolling-restart the fleet, which felt embarrassing.

**The rewrite**

We spent three weeks on the Go rewrite. The team had two experienced Go developers
and two who were Go-curious. The final service is 820 lines (32% smaller) and handles
the same logic.

Go's goroutine-per-request model meant we could eliminate the multiprocessing layer
entirely. Memory is stable at ~45 MB resident after a week of continuous load — no
restarts needed.

**What we gained**

- Deployment binary is a single 8 MB static file. No virtualenv, no wheel hell.
- p99 latency dropped from 95ms to 18ms.
- Zero memory drift in four months of production.
- Compile-time type checking caught three bugs we didn't know we had.

**What we miss from Python**

- The ecosystem. boto3, pandas, requests — all richer than their Go equivalents.
- Prototyping speed. A new feature in Python takes half the keystrokes.
- Readable stack traces. Go's goroutine dumps are dense.
- Dynamic typing for truly one-off scripts. Go is over-engineered for glue code.

**The honest conclusion**

Go was the right call for this specific service: high throughput, low memory budget,
long-running process, stable interface. For a data-pipeline script or a one-off
migration? We'd still reach for Python.`,
	},
	{
		title:  "Testing strategies for Go microservices",
		author: "gopher@eng.io",
		body: `Go's standard testing package is deceptively powerful. We've iterated on our
testing strategy for two years, and this is the setup we'd build from day one if
we were starting fresh.

**Table-driven tests as the default**

For any function with more than two meaningful input combinations we use table-driven
tests. The pattern is idiomatic Go and scales well:

    func TestParsePostID(t *testing.T) {
        tests := []struct {
            name    string
            input   string
            want    int
            wantErr bool
        }{
            {"valid",        "42",   42, false},
            {"zero",         "0",    0,  false},
            {"negative",     "-1",   0,  true},
            {"non-numeric",  "abc",  0,  true},
            {"empty",        "",     0,  true},
        }
        for _, tt := range tests {
            t.Run(tt.name, func(t *testing.T) {
                got, err := parsePostID(tt.input)
                if (err != nil) != tt.wantErr {
                    t.Fatalf("wantErr=%v, got err=%v", tt.wantErr, err)
                }
                if got != tt.want {
                    t.Errorf("want %d, got %d", tt.want, got)
                }
            })
        }
    }

**Test doubles without frameworks**

We avoid testify/mock and mockery for the DB layer. Instead we define small interfaces
and implement them with in-memory structs for tests:

    type PostStore interface {
        Get(ctx context.Context, id int) (*Post, error)
        List(ctx context.Context) ([]*Post, error)
    }

    type memPostStore struct{ posts map[int]*Post }

This keeps test binaries small, avoids code-generation steps in CI, and makes the
test doubles readable by anyone.

**Integration tests against a real DB**

For handler-level tests we spin up an in-memory SQLite database, run migrations,
and use net/http/httptest.NewRecorder(). No Docker, no test containers — just:

    db, _ := sql.Open("sqlite", ":memory:")
    migrate(db)
    seed(db)
    handler := &PostsHandler{DB: db}
    rr := httptest.NewRecorder()
    handler.ServeHTTP(rr, req)

Tests run in under two seconds on a laptop and under four in CI. We've never felt
the need for a separate "integration" stage.

**Coverage as a guide, not a target**

We aim for ~80% line coverage but we don't enforce it in CI. A test that exists
only to hit a line is worse than no test — it gives false confidence and has to be
maintained. We focus coverage effort on the error paths, which are most likely to
regress silently.`,
	},
}

var comments = []comment{
	// Post 1 — concurrency model
	{
		postTitle: "How Go's concurrency model changed the way we think about services",
		author:    "gopher@eng.io",
		body:      "The goroutine leak section hit home — we had the exact same issue with an unbuffered channel in a background poller. goleak in the test suite is now non-negotiable for us.",
	},
	{
		postTitle: "How Go's concurrency model changed the way we think about services",
		author:    "tom@eng.io",
		body:      "Great write-up. One pattern we've found useful on top of this: wrapping the fan-out in a semaphore (a buffered channel of empty structs) to cap concurrency when the downstream services have rate limits.",
	},
	{
		postTitle: "How Go's concurrency model changed the way we think about services",
		author:    "jess@eng.io",
		body:      "The channels-over-locks philosophy took me about a month to really internalise. Once it clicked, I stopped reaching for sync.Mutex for anything except hot paths.",
	},
	{
		postTitle: "How Go's concurrency model changed the way we think about services",
		author:    "alex@eng.io",
		body:      "Worth mentioning context cancellation too — propagating ctx through every goroutine and selecting on ctx.Done() is what keeps a graceful shutdown actually graceful.",
	},

	// Post 2 — profiling
	{
		postTitle: "From 500ms to 12ms: profiling and optimizing our Go API",
		author:    "gopher@eng.io",
		body:      "The pprof tip alone saved us a full afternoon last sprint. We were blaming the network when the real issue was allocations inside a hot serialisation loop.",
	},
	{
		postTitle: "From 500ms to 12ms: profiling and optimizing our Go API",
		author:    "tom@eng.io",
		body:      "singleflight is criminally underused. We use it for our config-reload path too — prevents thundering herd when all workers notice a config change at the same moment.",
	},
	{
		postTitle: "From 500ms to 12ms: profiling and optimizing our Go API",
		author:    "alex@eng.io",
		body:      "Have you looked at sonic or segmentio/encoding for JSON? We swapped encoding/json on our highest-traffic endpoints and shaved another 20ms without changing any business logic.",
	},
	{
		postTitle: "From 500ms to 12ms: profiling and optimizing our Go API",
		author:    "jess@eng.io",
		body:      "The N+1 query pattern is so insidious because it looks correct in isolation. We now have a Datadog monitor on queries-per-request that alerts if any endpoint averages more than 5.",
	},

	// Post 3 — error handling
	{
		postTitle: "Error handling in Go: patterns we've settled on after 3 years",
		author:    "gopher@eng.io",
		body:      "We handle errors slightly differently at the boundary — we have a thin middleware that unwraps and maps to HTTP status, so handlers just return typed errors without touching ResponseWriter at all. Keeps the handler logic clean.",
	},
	{
		postTitle: "Error handling in Go: patterns we've settled on after 3 years",
		author:    "jess@eng.io",
		body:      "The point about pkg/errors being redundant post-1.13 is important. We had both in our go.mod for months because nobody wanted to do the migration. Finally did it — removed 1,200 lines of boilerplate.",
	},
	{
		postTitle: "Error handling in Go: patterns we've settled on after 3 years",
		author:    "tom@eng.io",
		body:      "Great post, have you considered using a structured error type across all domain packages so you can attach an HTTP status code directly to the error? Eliminates the switch statement in the middleware.",
	},
	{
		postTitle: "Error handling in Go: patterns we've settled on after 3 years",
		author:    "alex@eng.io",
		body:      "Agreed on panic/recover. The one place we allow it is in tests — t.Fatal is fine, but panicking in a handler and recovering in middleware hides too much information in pprof.",
	},

	// Post 4 — Python rewrite
	{
		postTitle: "Why we rewrote our Python service in Go",
		author:    "gopher@eng.io",
		body:      "Honest comparison, appreciate that. The single-binary deployment point deserves more emphasis — our Kubernetes rollout time dropped by 40 seconds because we no longer install pip packages in the image build.",
	},
	{
		postTitle: "Why we rewrote our Python service in Go",
		author:    "jess@eng.io",
		body:      "The part about missing Python for glue code is real. We keep a small Python service for anything that needs heavy data-science libraries and only reach for Go when we need the runtime characteristics you described.",
	},
	{
		postTitle: "Why we rewrote our Python service in Go",
		author:    "alex@eng.io",
		body:      "32% line reduction surprised me. In my experience Go is usually more verbose than Python. Did the smaller count come from eliminating the multiprocessing scaffolding?",
	},
	{
		postTitle: "Why we rewrote our Python service in Go",
		author:    "tom@eng.io",
		body:      "The memory drift issue you described — we saw that too in a long-running Python consumer. In our case it was a large dict that accumulated deduplication keys and was never evicted. Classic TTL-cache fix, but Go's escape analysis would have made the problem far more visible.",
	},

	// Post 5 — testing
	{
		postTitle: "Testing strategies for Go microservices",
		author:    "alex@eng.io",
		body:      "The in-memory SQLite approach for integration tests is underrated. We tried testcontainers for a while but the startup overhead made our CI suite 4 minutes longer for no real confidence gain.",
	},
	{
		postTitle: "Testing strategies for Go microservices",
		author:    "jess@eng.io",
		body:      "Table-driven tests are the one pattern I evangelize to every new Go hire on day one. The t.Run subtests mean you can run a single failing case with -run TestParsePostID/negative.",
	},
	{
		postTitle: "Testing strategies for Go microservices",
		author:    "gopher@eng.io",
		body:      "Great post, have you looked at quamina or rapid for property-based testing? We've been exploring it for the parser layer — catches edge cases that table tests don't articulate.",
	},
	{
		postTitle: "Testing strategies for Go microservices",
		author:    "tom@eng.io",
		body:      "The coverage-as-guide-not-target framing is exactly right. Our previous team enforced 90% coverage and it produced hundreds of tests that only assert the happy path returns 200.",
	},
}

// Run inserts seed posts and comments if the posts table is empty.
func Run(db *sql.DB) error {
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM posts").Scan(&count); err != nil {
		return fmt.Errorf("count posts: %w", err)
	}
	if count > 0 {
		log.Println("seed: data already present, skipping")
		return nil
	}

	// Insert posts and collect title→id mapping.
	postIDs := make(map[string]int64, len(posts))
	for _, p := range posts {
		res, err := db.Exec(
			"INSERT INTO posts (title, body, author) VALUES (?, ?, ?)",
			p.title, p.body, p.author,
		)
		if err != nil {
			return fmt.Errorf("insert post %q: %w", p.title, err)
		}
		id, _ := res.LastInsertId()
		postIDs[p.title] = id
	}

	// Insert comments.
	for _, c := range comments {
		pid, ok := postIDs[c.postTitle]
		if !ok {
			return fmt.Errorf("seed: no post found for comment on %q", c.postTitle)
		}
		if _, err := db.Exec(
			"INSERT INTO comments (post_id, author, body) VALUES (?, ?, ?)",
			pid, c.author, c.body,
		); err != nil {
			return fmt.Errorf("insert comment by %s: %w", c.author, err)
		}
	}

	log.Printf("seed: inserted %d posts and %d comments", len(posts), len(comments))
	return nil
}
