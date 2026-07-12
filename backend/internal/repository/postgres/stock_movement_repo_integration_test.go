package postgres

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"yubiteck/backend/internal/domain"
)

func TestStockMovementRepository_CreateAndListByItemWarehouse(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))
	repo := NewStockMovementRepository(db)

	for i := range 3 {
		m := &domain.StockMovement{
			ItemID:        item.ID,
			WarehouseID:   w.ID,
			Type:          domain.StockMovementTypeIn,
			Quantity:      10,
			ReferenceType: domain.StockReferenceTypeInventoryIn,
			ReferenceID:   uuid.New(),
		}
		if err := repo.Create(ctx, m); err != nil {
			t.Fatalf("Create movement %d: %v", i, err)
		}
		if m.ID == uuid.Nil {
			t.Fatal("expected movement ID to be populated")
		}
	}

	movements, total, err := repo.ListByItemWarehouse(ctx, item.ID, w.ID, 1, 2)
	if err != nil {
		t.Fatalf("ListByItemWarehouse: %v", err)
	}
	if total != 3 {
		t.Fatalf("expected total 3, got %d", total)
	}
	if len(movements) != 2 {
		t.Fatalf("expected page size 2, got %d", len(movements))
	}
	// newest first
	if movements[0].CreatedAt.Before(movements[1].CreatedAt) {
		t.Fatalf("expected newest-first order, got %v then %v", movements[0].CreatedAt, movements[1].CreatedAt)
	}
}
