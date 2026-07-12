// Package seed populates demo data on first boot, gated by the SEED env var.
package seed

import (
	"context"
	"log/slog"

	"github.com/jmoiron/sqlx"
)

// Run seeds demo data if enabled and the items table is empty.
// The actual seed content is implemented once the stock-in service exists
// (PRD §5.6) — for now this only reports whether seeding would occur.
func Run(ctx context.Context, db *sqlx.DB, enabled bool) error {
	if !enabled {
		slog.Info("seed skipped", "reason", "SEED=false")
		return nil
	}

	var count int
	if err := db.GetContext(ctx, &count, "SELECT count(*) FROM items"); err != nil {
		return err
	}

	if count > 0 {
		slog.Info("seed skipped", "reason", "items table not empty")
		return nil
	}

	slog.Info("seed pending", "reason", "stock-in service not yet implemented")
	return nil
}
