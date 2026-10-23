package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

func TestStockAllocationRepository_CreateAndListUnreleasedAndRelease(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	inDoc := newTestInventoryIn(w.ID, item.ID, "REF-"+uniqueSuffix(), time.Now())
	if err := NewInventoryInRepository(db).Create(ctx, inDoc); err != nil {
		t.Fatalf("create inventory in: %v", err)
	}
	batch := &domain.StockBatch{
		ItemID: item.ID, WarehouseID: w.ID, SourceInLineID: inDoc.Lines[0].ID,
		InitialQty: 20, RemainingQty: 20, UnitCost: 5, ReceivedAt: time.Now(),
	}
	if err := NewStockBatchRepository(db).Create(ctx, batch); err != nil {
		t.Fatalf("create batch: %v", err)
	}

	outDoc := newTestInventoryOut(w.ID, item.ID, "REF-"+uniqueSuffix(), time.Now())
	if err := NewInventoryOutRepository(db).Create(ctx, outDoc); err != nil {
		t.Fatalf("create inventory out: %v", err)
	}
	lineID := outDoc.Lines[0].ID

	allocRepo := NewStockAllocationRepository(db)
	alloc := &domain.StockAllocation{InventoryOutLineID: lineID, StockBatchID: batch.ID, Quantity: 5}
	if err := allocRepo.Create(ctx, alloc); err != nil {
		t.Fatalf("Create allocation: %v", err)
	}
	if alloc.ID == uuid.Nil {
		t.Fatal("expected allocation ID to be populated")
	}

	unreleased, err := allocRepo.ListUnreleasedByInventoryOutLineIDs(ctx, []uuid.UUID{lineID})
	if err != nil {
		t.Fatalf("ListUnreleasedByInventoryOutLineIDs: %v", err)
	}
	if len(unreleased) != 1 || unreleased[0].ID != alloc.ID || unreleased[0].ReleasedAt != nil {
		t.Fatalf("expected 1 unreleased allocation, got %+v", unreleased)
	}

	if err := allocRepo.Release(ctx, alloc.ID, time.Now()); err != nil {
		t.Fatalf("Release: %v", err)
	}

	afterRelease, err := allocRepo.ListUnreleasedByInventoryOutLineIDs(ctx, []uuid.UUID{lineID})
	if err != nil {
		t.Fatalf("ListUnreleasedByInventoryOutLineIDs after release: %v", err)
	}
	if len(afterRelease) != 0 {
		t.Fatalf("expected 0 unreleased allocations after release, got %+v", afterRelease)
	}
}

func TestStockAllocationRepository_ListUnreleasedByInventoryOutLineIDs_Empty(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	repo := NewStockAllocationRepository(db)

	result, err := repo.ListUnreleasedByInventoryOutLineIDs(ctx, nil)
	if err != nil || len(result) != 0 {
		t.Fatalf("expected empty result for nil ids, got %+v err=%v", result, err)
	}
}
