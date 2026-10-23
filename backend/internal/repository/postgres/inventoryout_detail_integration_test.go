package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
	"inventory/backend/internal/usecase"
)

// TestInventoryOutUsecase_GetLineAllocations_RealDB proves the Out detail
// endpoint's FIFO evidence (PRD.md §7 decision, 2026-07-13) end to end
// against a real Postgres: allocations join their origin batch's
// received_at/unit_cost, and cancelling the document leaves released_at
// populated on the historical allocations rather than hiding them.
func TestInventoryOutUsecase_GetLineAllocations_RealDB(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	inUC := usecase.NewInventoryInPostUsecase(
		NewInventoryInRepository(db), NewStockBatchRepository(db), NewStockBalanceRepository(db), NewStockMovementRepository(db), NewTxManager(db), &countingBroadcaster{},
	)
	inA := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 50, UnitCost: 10}}}
	if err := NewInventoryInRepository(db).Create(ctx, inA); err != nil {
		t.Fatalf("create in A: %v", err)
	}
	if _, err := inUC.Post(ctx, inA.ID); err != nil {
		t.Fatalf("post in A: %v", err)
	}
	inB := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 30, UnitCost: 11}}}
	if err := NewInventoryInRepository(db).Create(ctx, inB); err != nil {
		t.Fatalf("create in B: %v", err)
	}
	if _, err := inUC.Post(ctx, inB.ID); err != nil {
		t.Fatalf("post in B: %v", err)
	}

	out := &domain.InventoryOut{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryOutLine{{ItemID: item.ID, Quantity: 60}}}
	if err := NewInventoryOutRepository(db).Create(ctx, out); err != nil {
		t.Fatalf("create out: %v", err)
	}

	broadcaster := &countingBroadcaster{}
	outPostUC := usecase.NewInventoryOutPostUsecase(
		NewInventoryOutRepository(db), NewStockBatchRepository(db), NewStockBalanceRepository(db), NewStockMovementRepository(db), NewStockAllocationRepository(db), NewTxManager(db), broadcaster,
	)
	posted, err := outPostUC.Post(ctx, out.ID)
	if err != nil {
		t.Fatalf("Post: %v", err)
	}

	outUC := usecase.NewInventoryOutUsecase(NewInventoryOutRepository(db), NewStockAllocationRepository(db), NewStockBatchRepository(db), NewTxManager(db))
	lineIDs := []uuid.UUID{posted.Lines[0].ID}

	allocations, err := outUC.GetLineAllocations(ctx, lineIDs)
	if err != nil {
		t.Fatalf("GetLineAllocations: %v", err)
	}
	if len(allocations) != 2 {
		t.Fatalf("expected 2 allocations (one per batch touched), got %+v", allocations)
	}
	// Allocations are created oldest-batch-first during FIFO posting, so the
	// natural (created_at) order already matches received_at order here.
	if allocations[0].Quantity != 50 || !allocations[0].ReceivedAt.Equal(inA.DocDate) {
		t.Fatalf("expected first allocation to be batch A (50 units, received %v), got %+v", inA.DocDate, allocations[0])
	}
	if allocations[1].Quantity != 10 || !allocations[1].ReceivedAt.Equal(inB.DocDate) {
		t.Fatalf("expected second allocation to be batch B (10 units, received %v), got %+v", inB.DocDate, allocations[1])
	}
	if allocations[0].UnitCost != 10 || allocations[1].UnitCost != 11 {
		t.Fatalf("expected unit costs to carry through from origin batch, got %+v", allocations)
	}
	for _, a := range allocations {
		if a.ReleasedAt != nil {
			t.Fatalf("expected released_at nil before cancel, got %+v", a)
		}
	}

	cancelUC := usecase.NewInventoryOutCancelUsecase(
		NewInventoryOutRepository(db), NewStockBatchRepository(db), NewStockBalanceRepository(db), NewStockMovementRepository(db), NewStockAllocationRepository(db), NewTxManager(db), broadcaster,
	)
	if _, err := cancelUC.Cancel(ctx, out.ID); err != nil {
		t.Fatalf("Cancel: %v", err)
	}

	afterCancel, err := outUC.GetLineAllocations(ctx, lineIDs)
	if err != nil {
		t.Fatalf("GetLineAllocations after cancel: %v", err)
	}
	if len(afterCancel) != 2 {
		t.Fatalf("expected allocations to remain visible after cancel (audit trail), got %+v", afterCancel)
	}
	for _, a := range afterCancel {
		if a.ReleasedAt == nil {
			t.Fatalf("expected released_at populated after cancel, got %+v", a)
		}
	}
}
