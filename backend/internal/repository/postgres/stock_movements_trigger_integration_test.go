package postgres

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

// TestStockMovementsTrigger_RejectsUpdateAndDelete verifies the DB-level
// defense-in-depth from PRD.md §4.10: stock_movements must reject UPDATE and
// DELETE even via raw SQL that bypasses the application (which never exposes
// those methods on the repository in the first place).
func TestStockMovementsTrigger_RejectsUpdateAndDelete(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	w := &domain.Warehouse{Code: "WH-" + uniqueSuffix(), Name: "Trigger Test Warehouse"}
	if err := NewWarehouseRepository(db).Create(ctx, w); err != nil {
		t.Fatalf("create warehouse: %v", err)
	}

	i := &domain.Item{SKU: "SKU-" + uniqueSuffix(), Name: "Trigger Test Item", Unit: "pcs"}
	if err := NewItemRepository(db).Create(ctx, i); err != nil {
		t.Fatalf("create item: %v", err)
	}

	var movementID uuid.UUID
	const insert = `
		INSERT INTO stock_movements (item_id, warehouse_id, type, quantity, reference_type, reference_id)
		VALUES ($1, $2, 'IN', 10, 'inventory_in', $3)
		RETURNING id`
	if err := db.QueryRowxContext(ctx, insert, i.ID, w.ID, uuid.New()).Scan(&movementID); err != nil {
		t.Fatalf("insert stock_movement: %v", err)
	}

	if _, err := db.ExecContext(ctx, `UPDATE stock_movements SET quantity = 99 WHERE id = $1`, movementID); err == nil {
		t.Fatal("expected UPDATE on stock_movements to fail, got nil error")
	}

	if _, err := db.ExecContext(ctx, `DELETE FROM stock_movements WHERE id = $1`, movementID); err == nil {
		t.Fatal("expected DELETE on stock_movements to fail, got nil error")
	}

	var quantity int
	if err := db.QueryRowxContext(ctx, `SELECT quantity FROM stock_movements WHERE id = $1`, movementID).Scan(&quantity); err != nil {
		t.Fatalf("row should still exist unchanged: %v", err)
	}
	if quantity != 10 {
		t.Fatalf("expected quantity to remain 10, got %d", quantity)
	}
}
