package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	_ "github.com/lib/pq"
)

// newTestDB connects to a real Postgres instance for integration tests.
// It skips the test if no database is reachable, so `go test ./...` still
// passes without Postgres running; set TEST_DATABASE_DSN or run
// `docker compose up -d db` to exercise it for real.
func newTestDB(t *testing.T) *sqlx.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@localhost:5432/inventory?sslmode=disable"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	db, err := sqlx.ConnectContext(ctx, "postgres", dsn)
	if err != nil {
		t.Skipf("postgres not available at %s (set TEST_DATABASE_DSN or run `docker compose up -d db`): %v", dsn, err)
	}

	return db
}

// uniqueSuffix generates a short random string so integration tests can
// build unique-constraint-safe values (codes, SKUs, reference numbers)
// without needing per-test transactional rollback.
func uniqueSuffix() string {
	return uuid.NewString()[:8]
}
