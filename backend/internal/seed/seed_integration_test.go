package seed

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	_ "github.com/lib/pq"
)

// newTestDB mirrors repository/postgres's own helper: skip if no Postgres is
// reachable so `go test ./...` still passes without a DB (PLAN.md Phase 12).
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

// TestRunIdempotent proves Run() only ever seeds once: first call against an
// empty items table creates the full demo dataset, a second call is a no-op
// (no duplicate warehouses/items/documents). Skips instead of failing when
// the shared test DB already has data from another test suite's run, since
// the "items table empty" gate is a global precondition this test can't
// control when TEST_DATABASE_DSN is shared across packages.
func TestRunIdempotent(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	var itemCount int
	if err := db.GetContext(ctx, &itemCount, "SELECT count(*) FROM items"); err != nil {
		t.Fatalf("count items: %v", err)
	}
	if itemCount > 0 {
		t.Skip("items table already has data from another suite — run against a fresh DB to exercise seed.Run's empty-table path")
	}

	if err := Run(ctx, db, true); err != nil {
		t.Fatalf("first Run: %v", err)
	}

	seedWarehouseCount := countWhere(t, db, "warehouses", "code IN ('WH-JKT','WH-SBY')")
	seedItemCount := countWhere(t, db, "items", "sku IN ('SKU-BOLT','SKU-NUT','SKU-WASH','SKU-SCRW','SKU-BRKT')")
	seedDocCount := countWhere(t, db, "inventory_ins", "reference_number LIKE 'SEED-IN-%'")
	postedDocCount := countWhere(t, db, "inventory_ins", "reference_number LIKE 'SEED-IN-%' AND status = 'posted'")

	if seedWarehouseCount != len(seedWarehouses) {
		t.Fatalf("expected %d seed warehouses, got %d", len(seedWarehouses), seedWarehouseCount)
	}
	if seedItemCount != len(seedItems) {
		t.Fatalf("expected %d seed items, got %d", len(seedItems), seedItemCount)
	}
	if seedDocCount != len(seedDocuments) {
		t.Fatalf("expected %d seed documents, got %d", len(seedDocuments), seedDocCount)
	}
	if postedDocCount != len(seedDocuments) {
		t.Fatalf("expected all %d seed documents posted, got %d", len(seedDocuments), postedDocCount)
	}

	// BOLT deliberately mirrors PRD.md TC-05's own example: batch A 50 units,
	// batch B 30 units — assert both batches actually exist with those exact
	// quantities so the seed is provably FIFO-demo-ready, not just "some data".
	var bolt struct {
		BatchCount int `db:"batch_count"`
		TotalQty   int `db:"total_qty"`
	}
	const boltQuery = `
		SELECT count(*) AS batch_count, coalesce(sum(sb.remaining_qty), 0) AS total_qty
		FROM stock_batches sb
		JOIN items i ON i.id = sb.item_id
		WHERE i.sku = 'SKU-BOLT'`
	if err := db.GetContext(ctx, &bolt, boltQuery); err != nil {
		t.Fatalf("query bolt batches: %v", err)
	}
	if bolt.BatchCount != 2 || bolt.TotalQty != 80 {
		t.Fatalf("expected SKU-BOLT to have 2 batches totaling 80 units, got %d batches totaling %d", bolt.BatchCount, bolt.TotalQty)
	}

	// Second call must be a pure no-op: same counts, no error.
	if err := Run(ctx, db, true); err != nil {
		t.Fatalf("second Run: %v", err)
	}

	if got := countWhere(t, db, "warehouses", "code IN ('WH-JKT','WH-SBY')"); got != seedWarehouseCount {
		t.Fatalf("second Run changed warehouse count: %d -> %d", seedWarehouseCount, got)
	}
	if got := countWhere(t, db, "items", "sku IN ('SKU-BOLT','SKU-NUT','SKU-WASH','SKU-SCRW','SKU-BRKT')"); got != seedItemCount {
		t.Fatalf("second Run changed item count: %d -> %d", seedItemCount, got)
	}
	if got := countWhere(t, db, "inventory_ins", "reference_number LIKE 'SEED-IN-%'"); got != seedDocCount {
		t.Fatalf("second Run changed document count: %d -> %d", seedDocCount, got)
	}
}

func countWhere(t *testing.T, db *sqlx.DB, table, where string) int {
	t.Helper()
	var count int
	query := "SELECT count(*) FROM " + table + " WHERE " + where
	if err := db.GetContext(context.Background(), &count, query); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}
