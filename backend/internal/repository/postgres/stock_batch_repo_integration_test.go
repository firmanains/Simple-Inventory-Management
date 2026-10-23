package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

func TestStockBatchRepository_CreateAndLockFIFOBatches(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	otherW := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	doc := newTestInventoryIn(w.ID, item.ID, "REF-"+uniqueSuffix(), time.Now())
	if err := NewInventoryInRepository(db).Create(ctx, doc); err != nil {
		t.Fatalf("create inventory in: %v", err)
	}
	lineID := doc.Lines[0].ID

	batchRepo := NewStockBatchRepository(db)

	older := &domain.StockBatch{
		ItemID: item.ID, WarehouseID: w.ID, SourceInLineID: lineID,
		InitialQty: 50, RemainingQty: 50, UnitCost: 10, ReceivedAt: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
	}
	newer := &domain.StockBatch{
		ItemID: item.ID, WarehouseID: w.ID, SourceInLineID: lineID,
		InitialQty: 30, RemainingQty: 30, UnitCost: 11, ReceivedAt: time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC),
	}
	otherWarehouseBatch := &domain.StockBatch{
		ItemID: item.ID, WarehouseID: otherW.ID, SourceInLineID: lineID,
		InitialQty: 999, RemainingQty: 999, UnitCost: 1, ReceivedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	for _, b := range []*domain.StockBatch{older, newer, otherWarehouseBatch} {
		if err := batchRepo.Create(ctx, b); err != nil {
			t.Fatalf("Create batch: %v", err)
		}
		if b.ID == uuid.Nil || !b.IsActive {
			t.Fatalf("expected batch to be populated and active, got %+v", b)
		}
	}

	batches, err := batchRepo.LockFIFOBatches(ctx, item.ID, w.ID)
	if err != nil {
		t.Fatalf("LockFIFOBatches: %v", err)
	}
	if len(batches) != 2 {
		t.Fatalf("expected 2 batches scoped to warehouse w, got %d", len(batches))
	}
	if batches[0].ID != older.ID || batches[1].ID != newer.ID {
		t.Fatalf("expected FIFO order [older, newer], got [%v, %v]", batches[0].ID, batches[1].ID)
	}
}

func TestStockBatchRepository_LockBySourceInLineIDsAndLockByIDs(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	doc := newTestInventoryIn(w.ID, item.ID, "REF-"+uniqueSuffix(), time.Now())
	if err := NewInventoryInRepository(db).Create(ctx, doc); err != nil {
		t.Fatalf("create inventory in: %v", err)
	}
	lineID := doc.Lines[0].ID

	batchRepo := NewStockBatchRepository(db)
	batch := &domain.StockBatch{
		ItemID: item.ID, WarehouseID: w.ID, SourceInLineID: lineID,
		InitialQty: 20, RemainingQty: 20, UnitCost: 5, ReceivedAt: time.Now(),
	}
	if err := batchRepo.Create(ctx, batch); err != nil {
		t.Fatalf("Create batch: %v", err)
	}

	bySource, err := batchRepo.LockBySourceInLineIDs(ctx, []uuid.UUID{lineID})
	if err != nil {
		t.Fatalf("LockBySourceInLineIDs: %v", err)
	}
	if len(bySource) != 1 || bySource[0].ID != batch.ID {
		t.Fatalf("expected 1 batch matching source line, got %+v", bySource)
	}

	byID, err := batchRepo.LockByIDs(ctx, []uuid.UUID{batch.ID})
	if err != nil {
		t.Fatalf("LockByIDs: %v", err)
	}
	if len(byID) != 1 || byID[0].ID != batch.ID {
		t.Fatalf("expected 1 batch matching id, got %+v", byID)
	}

	empty, err := batchRepo.LockByIDs(ctx, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("expected empty result for empty ids, got %+v err=%v", empty, err)
	}
}

func TestStockBatchRepository_UpdateRemainingQtyAndDeactivate(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	doc := newTestInventoryIn(w.ID, item.ID, "REF-"+uniqueSuffix(), time.Now())
	if err := NewInventoryInRepository(db).Create(ctx, doc); err != nil {
		t.Fatalf("create inventory in: %v", err)
	}

	batchRepo := NewStockBatchRepository(db)
	batch := &domain.StockBatch{
		ItemID: item.ID, WarehouseID: w.ID, SourceInLineID: doc.Lines[0].ID,
		InitialQty: 20, RemainingQty: 20, UnitCost: 5, ReceivedAt: time.Now(),
	}
	if err := batchRepo.Create(ctx, batch); err != nil {
		t.Fatalf("Create batch: %v", err)
	}

	if err := batchRepo.UpdateRemainingQty(ctx, batch.ID, 5); err != nil {
		t.Fatalf("UpdateRemainingQty: %v", err)
	}
	updated, err := batchRepo.LockByIDs(ctx, []uuid.UUID{batch.ID})
	if err != nil || len(updated) != 1 || updated[0].RemainingQty != 5 {
		t.Fatalf("expected remaining_qty 5, got %+v err=%v", updated, err)
	}

	if err := batchRepo.Deactivate(ctx, batch.ID); err != nil {
		t.Fatalf("Deactivate: %v", err)
	}
	fifo, err := batchRepo.LockFIFOBatches(ctx, item.ID, w.ID)
	if err != nil {
		t.Fatalf("LockFIFOBatches: %v", err)
	}
	for _, b := range fifo {
		if b.ID == batch.ID {
			t.Fatal("expected deactivated batch to be excluded from FIFO query")
		}
	}
}
