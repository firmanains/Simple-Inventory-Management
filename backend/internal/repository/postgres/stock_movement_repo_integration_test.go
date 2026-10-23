package postgres

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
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

func TestStockMovementRepository_ListByItemID(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	whA := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	whB := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))
	repo := NewStockMovementRepository(db)

	// Movements across two warehouses for the same item — ListByItemID is
	// scoped to item only (no warehouse in the URL), unlike
	// ListByItemWarehouse.
	for _, wh := range []uuid.UUID{whA.ID, whA.ID, whB.ID} {
		m := &domain.StockMovement{
			ItemID:        item.ID,
			WarehouseID:   wh,
			Type:          domain.StockMovementTypeIn,
			Quantity:      10,
			ReferenceType: domain.StockReferenceTypeInventoryIn,
			ReferenceID:   uuid.New(),
		}
		if err := repo.Create(ctx, m); err != nil {
			t.Fatalf("Create movement: %v", err)
		}
	}

	page1, total, err := repo.ListByItemID(ctx, item.ID, 1, 2)
	if err != nil {
		t.Fatalf("ListByItemID page 1: %v", err)
	}
	if total != 3 {
		t.Fatalf("expected total 3, got %d", total)
	}
	if len(page1) != 2 {
		t.Fatalf("expected page size 2, got %d", len(page1))
	}

	page2, total, err := repo.ListByItemID(ctx, item.ID, 2, 2)
	if err != nil {
		t.Fatalf("ListByItemID page 2: %v", err)
	}
	if total != 3 {
		t.Fatalf("expected total 3, got %d", total)
	}
	if len(page2) != 1 {
		t.Fatalf("expected 1 row on page 2, got %d", len(page2))
	}
	if page1[0].CreatedAt.Before(page1[1].CreatedAt) {
		t.Fatalf("expected newest-first order within page 1")
	}
}
