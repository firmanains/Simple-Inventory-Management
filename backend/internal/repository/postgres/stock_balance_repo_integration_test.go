package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"yubiteck/backend/internal/domain"
)

func TestStockBalanceRepository_EnsureExistsIsIdempotentAndLockForUpdate(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))
	repo := NewStockBalanceRepository(db)

	if err := repo.EnsureExists(ctx, item.ID, w.ID); err != nil {
		t.Fatalf("EnsureExists first call: %v", err)
	}
	if err := repo.EnsureExists(ctx, item.ID, w.ID); err != nil {
		t.Fatalf("EnsureExists second call should be a no-op, got: %v", err)
	}

	bal, err := repo.LockForUpdate(ctx, item.ID, w.ID)
	if err != nil {
		t.Fatalf("LockForUpdate: %v", err)
	}
	if bal.Qty != 0 {
		t.Fatalf("expected qty 0 for freshly ensured balance, got %d", bal.Qty)
	}
}

func TestStockBalanceRepository_LockForUpdate_NotFound(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	repo := NewStockBalanceRepository(db)

	_, err := repo.LockForUpdate(ctx, uuid.New(), uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestStockBalanceRepository_AdjustQty(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))
	repo := NewStockBalanceRepository(db)

	if err := repo.EnsureExists(ctx, item.ID, w.ID); err != nil {
		t.Fatalf("EnsureExists: %v", err)
	}
	if err := repo.AdjustQty(ctx, item.ID, w.ID, 10); err != nil {
		t.Fatalf("AdjustQty +10: %v", err)
	}
	if err := repo.AdjustQty(ctx, item.ID, w.ID, -3); err != nil {
		t.Fatalf("AdjustQty -3: %v", err)
	}

	bal, err := repo.LockForUpdate(ctx, item.ID, w.ID)
	if err != nil {
		t.Fatalf("LockForUpdate: %v", err)
	}
	if bal.Qty != 7 {
		t.Fatalf("expected qty 7, got %d", bal.Qty)
	}
}

func TestStockBalanceRepository_GetByItemIDAndGetByWarehouseID(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	whA := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	whB := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	itemX := createTestItem(t, ctx, NewItemRepository(db))
	itemY := createTestItem(t, ctx, NewItemRepository(db))
	repo := NewStockBalanceRepository(db)

	for _, pair := range []struct {
		itemID, warehouseID uuid.UUID
		qty                 int
	}{
		{itemX.ID, whA.ID, 5},
		{itemX.ID, whB.ID, 8},
		{itemY.ID, whA.ID, 3},
	} {
		if err := repo.EnsureExists(ctx, pair.itemID, pair.warehouseID); err != nil {
			t.Fatalf("EnsureExists: %v", err)
		}
		if err := repo.AdjustQty(ctx, pair.itemID, pair.warehouseID, pair.qty); err != nil {
			t.Fatalf("AdjustQty: %v", err)
		}
	}

	byItem, err := repo.GetByItemID(ctx, itemX.ID)
	if err != nil {
		t.Fatalf("GetByItemID: %v", err)
	}
	if len(byItem) != 2 {
		t.Fatalf("expected 2 balances for itemX across warehouses, got %d", len(byItem))
	}

	byWarehouse, total, err := repo.GetByWarehouseID(ctx, whA.ID, 1, 20)
	if err != nil {
		t.Fatalf("GetByWarehouseID: %v", err)
	}
	if len(byWarehouse) != 2 || total != 2 {
		t.Fatalf("expected 2 balances for warehouse A across items, got %d (total %d)", len(byWarehouse), total)
	}
}
