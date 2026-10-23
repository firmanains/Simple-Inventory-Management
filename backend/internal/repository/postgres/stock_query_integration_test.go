package postgres

import (
	"context"
	"testing"

	"inventory/backend/internal/usecase"
)

func TestStockQueryUsecase_GetItemStock_TotalQtyAggregation(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	whA := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	whB := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	balanceRepo := NewStockBalanceRepository(db)

	if err := balanceRepo.EnsureExists(ctx, item.ID, whA.ID); err != nil {
		t.Fatalf("EnsureExists whA: %v", err)
	}
	if err := balanceRepo.AdjustQty(ctx, item.ID, whA.ID, 15); err != nil {
		t.Fatalf("AdjustQty whA: %v", err)
	}
	if err := balanceRepo.EnsureExists(ctx, item.ID, whB.ID); err != nil {
		t.Fatalf("EnsureExists whB: %v", err)
	}
	if err := balanceRepo.AdjustQty(ctx, item.ID, whB.ID, 7); err != nil {
		t.Fatalf("AdjustQty whB: %v", err)
	}

	uc := usecase.NewStockQueryUsecase(
		NewItemRepository(db),
		NewWarehouseRepository(db),
		balanceRepo,
		NewStockMovementRepository(db),
	)

	stock, err := uc.GetItemStock(ctx, item.ID)
	if err != nil {
		t.Fatalf("GetItemStock: %v", err)
	}
	if stock.TotalQty != 22 {
		t.Fatalf("expected total_qty 22 (15+7 across warehouses), got %d", stock.TotalQty)
	}
	if len(stock.Balances) != 2 {
		t.Fatalf("expected 2 balance rows, got %d", len(stock.Balances))
	}
}
