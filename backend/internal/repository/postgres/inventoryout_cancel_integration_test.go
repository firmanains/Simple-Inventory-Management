package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
	"inventory/backend/internal/usecase"
)

// TestInventoryOutCancelUsecase_CancelFlow_TC07 covers PRD.md TC-07: cancel
// Out releases allocations back to their origin batches, balance is
// restored to its pre-out value, one REVERSAL_OUT movement is added per
// batch touched, and the original OUT movement rows are left untouched
// (append-only).
func TestInventoryOutCancelUsecase_CancelFlow_TC07(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	inRepo := NewInventoryInRepository(db)
	outRepo := NewInventoryOutRepository(db)
	batchRepo := NewStockBatchRepository(db)
	balanceRepo := NewStockBalanceRepository(db)
	movementRepo := NewStockMovementRepository(db)
	allocationRepo := NewStockAllocationRepository(db)

	inPostUC := usecase.NewInventoryInPostUsecase(inRepo, batchRepo, balanceRepo, movementRepo, NewTxManager(db), &countingBroadcaster{})
	inA := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 50, UnitCost: 10}}}
	if err := inRepo.Create(ctx, inA); err != nil {
		t.Fatalf("create in A: %v", err)
	}
	if _, err := inPostUC.Post(ctx, inA.ID); err != nil {
		t.Fatalf("post in A: %v", err)
	}
	inB := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 30, UnitCost: 11}}}
	if err := inRepo.Create(ctx, inB); err != nil {
		t.Fatalf("create in B: %v", err)
	}
	if _, err := inPostUC.Post(ctx, inB.ID); err != nil {
		t.Fatalf("post in B: %v", err)
	}

	balBeforeOut, err := balanceRepo.LockForUpdate(ctx, item.ID, w.ID)
	if err != nil {
		t.Fatalf("LockForUpdate before out: %v", err)
	}
	preOutQty := balBeforeOut.Qty // 80

	outPostUC := usecase.NewInventoryOutPostUsecase(outRepo, batchRepo, balanceRepo, movementRepo, allocationRepo, NewTxManager(db), &countingBroadcaster{})
	out := &domain.InventoryOut{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryOutLine{{ItemID: item.ID, Quantity: 60}}}
	if err := outRepo.Create(ctx, out); err != nil {
		t.Fatalf("create out: %v", err)
	}
	if _, err := outPostUC.Post(ctx, out.ID); err != nil {
		t.Fatalf("post out: %v", err)
	}

	movementsBefore, totalBefore, err := movementRepo.ListByItemWarehouse(ctx, item.ID, w.ID, 1, 100)
	if err != nil {
		t.Fatalf("ListByItemWarehouse before cancel: %v", err)
	}
	outMovementsBefore := map[uuid.UUID]domain.StockMovement{}
	for _, m := range movementsBefore {
		if m.Type == domain.StockMovementTypeOut {
			outMovementsBefore[m.ID] = m
		}
	}
	if len(outMovementsBefore) != 2 {
		t.Fatalf("expected 2 OUT movements before cancel (one per batch touched), got %d", len(outMovementsBefore))
	}

	allocsBefore, err := allocationRepo.ListUnreleasedByInventoryOutLineIDs(ctx, []uuid.UUID{out.Lines[0].ID})
	if err != nil || len(allocsBefore) != 2 {
		t.Fatalf("expected 2 unreleased allocations before cancel, got %+v err=%v", allocsBefore, err)
	}

	broadcaster := &countingBroadcaster{}
	cancelUC := usecase.NewInventoryOutCancelUsecase(outRepo, batchRepo, balanceRepo, movementRepo, allocationRepo, NewTxManager(db), broadcaster)

	result, err := cancelUC.Cancel(ctx, out.ID)
	if err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if result.Status != domain.DocumentStatusCancelled {
		t.Fatalf("expected status cancelled, got %s", result.Status)
	}

	// Allocations released.
	allocsAfter, err := allocationRepo.ListUnreleasedByInventoryOutLineIDs(ctx, []uuid.UUID{out.Lines[0].ID})
	if err != nil {
		t.Fatalf("ListUnreleasedByInventoryOutLineIDs after: %v", err)
	}
	if len(allocsAfter) != 0 {
		t.Fatalf("expected 0 unreleased allocations after cancel, got %+v", allocsAfter)
	}

	// Balance restored to its pre-out value.
	balAfter, err := balanceRepo.LockForUpdate(ctx, item.ID, w.ID)
	if err != nil || balAfter.Qty != preOutQty {
		t.Fatalf("expected balance restored to pre-out value %d, got %+v err=%v", preOutQty, balAfter, err)
	}

	// Batches restored to their pre-out remaining_qty.
	batches, err := batchRepo.LockFIFOBatches(ctx, item.ID, w.ID)
	if err != nil {
		t.Fatalf("LockFIFOBatches after: %v", err)
	}
	var remainingSum int
	for _, b := range batches {
		remainingSum += b.RemainingQty
	}
	if remainingSum != preOutQty {
		t.Fatalf("expected SUM(remaining_qty) restored to %d, got %d", preOutQty, remainingSum)
	}

	// Reversal ledger: exactly one REVERSAL_OUT per batch touched, and the
	// original OUT rows are byte-for-byte unchanged (append-only).
	movementsAfter, totalAfter, err := movementRepo.ListByItemWarehouse(ctx, item.ID, w.ID, 1, 100)
	if err != nil {
		t.Fatalf("ListByItemWarehouse after cancel: %v", err)
	}
	if totalAfter != totalBefore+2 {
		t.Fatalf("expected exactly 2 new REVERSAL_OUT rows added, before=%d after=%d", totalBefore, totalAfter)
	}
	reversalCount := 0
	for _, m := range movementsAfter {
		if m.Type == domain.StockMovementTypeReversalOut {
			reversalCount++
		}
		if original, ok := outMovementsBefore[m.ID]; ok {
			if m.Type != original.Type || m.Quantity != original.Quantity || !m.CreatedAt.Equal(original.CreatedAt) {
				t.Fatalf("original OUT movement row was mutated: before=%+v after=%+v", original, m)
			}
		}
	}
	if reversalCount != 2 {
		t.Fatalf("expected 2 REVERSAL_OUT rows, got %d", reversalCount)
	}

	if len(broadcaster.events) != 1 || broadcaster.events[0].Qty != preOutQty {
		t.Fatalf("unexpected broadcast events: %+v", broadcaster.events)
	}
}

func TestInventoryOutCancelUsecase_CancelFlow_DoubleCancelRejected(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	inRepo := NewInventoryInRepository(db)
	outRepo := NewInventoryOutRepository(db)
	batchRepo := NewStockBatchRepository(db)
	balanceRepo := NewStockBalanceRepository(db)
	movementRepo := NewStockMovementRepository(db)
	allocationRepo := NewStockAllocationRepository(db)

	inPostUC := usecase.NewInventoryInPostUsecase(inRepo, batchRepo, balanceRepo, movementRepo, NewTxManager(db), &countingBroadcaster{})
	in := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 20, UnitCost: 5}}}
	if err := inRepo.Create(ctx, in); err != nil {
		t.Fatalf("create in: %v", err)
	}
	if _, err := inPostUC.Post(ctx, in.ID); err != nil {
		t.Fatalf("post in: %v", err)
	}

	outPostUC := usecase.NewInventoryOutPostUsecase(outRepo, batchRepo, balanceRepo, movementRepo, allocationRepo, NewTxManager(db), &countingBroadcaster{})
	out := &domain.InventoryOut{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryOutLine{{ItemID: item.ID, Quantity: 5}}}
	if err := outRepo.Create(ctx, out); err != nil {
		t.Fatalf("create out: %v", err)
	}
	if _, err := outPostUC.Post(ctx, out.ID); err != nil {
		t.Fatalf("post out: %v", err)
	}

	cancelUC := usecase.NewInventoryOutCancelUsecase(outRepo, batchRepo, balanceRepo, movementRepo, allocationRepo, NewTxManager(db), &countingBroadcaster{})
	if _, err := cancelUC.Cancel(ctx, out.ID); err != nil {
		t.Fatalf("first cancel: %v", err)
	}

	_, err := cancelUC.Cancel(ctx, out.ID)
	if !errors.Is(err, domain.ErrInvalidStatusTransition) {
		t.Fatalf("expected ErrInvalidStatusTransition on double-cancel, got %v", err)
	}
}

func TestInventoryOutCancelUsecase_CancelFlow_DraftRejected(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	outRepo := NewInventoryOutRepository(db)
	batchRepo := NewStockBatchRepository(db)
	balanceRepo := NewStockBalanceRepository(db)
	movementRepo := NewStockMovementRepository(db)
	allocationRepo := NewStockAllocationRepository(db)

	out := &domain.InventoryOut{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryOutLine{{ItemID: item.ID, Quantity: 5}}}
	if err := outRepo.Create(ctx, out); err != nil {
		t.Fatalf("create out: %v", err)
	}

	cancelUC := usecase.NewInventoryOutCancelUsecase(outRepo, batchRepo, balanceRepo, movementRepo, allocationRepo, NewTxManager(db), &countingBroadcaster{})
	_, err := cancelUC.Cancel(ctx, out.ID)
	if !errors.Is(err, domain.ErrInvalidStatusTransition) {
		t.Fatalf("expected ErrInvalidStatusTransition for cancelling a draft, got %v", err)
	}
}
