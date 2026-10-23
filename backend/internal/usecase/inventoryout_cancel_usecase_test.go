package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

func TestInventoryOutCancelUsecase_Cancel_ReleasesToOriginBatch(t *testing.T) {
	docID := uuid.New()
	warehouseID := uuid.New()
	itemID := uuid.New()
	lineID := uuid.New()
	batchA := domain.StockBatch{ID: uuid.New(), ItemID: itemID, WarehouseID: warehouseID, InitialQty: 50, RemainingQty: 0}
	batchB := domain.StockBatch{ID: uuid.New(), ItemID: itemID, WarehouseID: warehouseID, InitialQty: 30, RemainingQty: 20}
	allocA := domain.StockAllocation{ID: uuid.New(), InventoryOutLineID: lineID, StockBatchID: batchA.ID, Quantity: 50}
	allocB := domain.StockAllocation{ID: uuid.New(), InventoryOutLineID: lineID, StockBatchID: batchB.ID, Quantity: 10}

	outRepo := &fakeInventoryOutRepo{
		lockForUpdateResult: &domain.InventoryOut{ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusPosted},
		getByIDResult: &domain.InventoryOut{
			ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusPosted,
			ReferenceNumber: "OUT-001",
			Lines:           []domain.InventoryOutLine{{ID: lineID, ItemID: itemID, Quantity: 60}},
		},
	}
	batchRepo := &fakeStockBatchRepo{lockByIDsResult: []domain.StockBatch{batchA, batchB}}
	movementRepo := &fakeStockMovementRepo{}
	allocationRepo := &fakeStockAllocationRepo{listUnreleasedResult: []domain.StockAllocation{allocA, allocB}}
	balanceRepo := newFakeStockBalanceRepo()
	balanceRepo.balances[balanceKey{itemID, warehouseID}] = 20
	broadcaster := &fakeBroadcaster{}

	uc := NewInventoryOutCancelUsecase(outRepo, batchRepo, balanceRepo, movementRepo, allocationRepo, &fakeTxManager{}, broadcaster)

	result, err := uc.Cancel(context.Background(), docID)
	if err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if result.Status != domain.DocumentStatusCancelled {
		t.Fatalf("expected status cancelled, got %s", result.Status)
	}
	if outRepo.markCancelledCalls != 1 {
		t.Fatalf("expected MarkCancelled called once, got %d", outRepo.markCancelledCalls)
	}

	if len(allocationRepo.releaseCalls) != 2 {
		t.Fatalf("expected 2 allocations released, got %d", len(allocationRepo.releaseCalls))
	}
	releasedIDs := map[uuid.UUID]bool{}
	for _, c := range allocationRepo.releaseCalls {
		releasedIDs[c.id] = true
	}
	if !releasedIDs[allocA.ID] || !releasedIDs[allocB.ID] {
		t.Fatalf("expected both allocations released, got %+v", allocationRepo.releaseCalls)
	}

	if len(batchRepo.updateRemainingQtyCalls) != 2 {
		t.Fatalf("expected 2 UpdateRemainingQty calls (one per batch touched), got %d", len(batchRepo.updateRemainingQtyCalls))
	}
	byBatch := map[uuid.UUID]int{}
	for _, c := range batchRepo.updateRemainingQtyCalls {
		byBatch[c.id] = c.remainingQty
	}
	if byBatch[batchA.ID] != 50 {
		t.Fatalf("expected batchA remaining restored to 50 (0+50), got %d", byBatch[batchA.ID])
	}
	if byBatch[batchB.ID] != 30 {
		t.Fatalf("expected batchB remaining restored to 30 (20+10), got %d", byBatch[batchB.ID])
	}

	if len(movementRepo.created) != 2 {
		t.Fatalf("expected 2 REVERSAL_OUT movements (one per batch, not per allocation), got %d", len(movementRepo.created))
	}
	for _, m := range movementRepo.created {
		if m.Type != domain.StockMovementTypeReversalOut || m.ReferenceID != docID {
			t.Fatalf("unexpected movement: %+v", m)
		}
	}

	if qty := balanceRepo.balances[balanceKey{itemID, warehouseID}]; qty != 80 {
		t.Fatalf("expected balance restored to 80 (20+60), got %d", qty)
	}

	if len(broadcaster.events) != 1 || broadcaster.events[0].Qty != 80 {
		t.Fatalf("unexpected broadcast events: %+v", broadcaster.events)
	}
	event := broadcaster.events[0]
	if event.ChangeType != domain.StockMovementTypeReversalOut || event.ChangeQuantity != 60 {
		t.Fatalf("unexpected broadcast change: %+v", event)
	}
	if event.ReferenceType != domain.StockReferenceTypeInventoryOut || event.ReferenceID != docID || event.ReferenceNumber != "OUT-001" {
		t.Fatalf("unexpected broadcast reference: %+v", event)
	}
}

func TestInventoryOutCancelUsecase_Cancel_RejectsNonPosted(t *testing.T) {
	docID := uuid.New()
	outRepo := &fakeInventoryOutRepo{
		lockForUpdateResult: &domain.InventoryOut{ID: docID, Status: domain.DocumentStatusDraft},
	}
	allocationRepo := &fakeStockAllocationRepo{}
	uc := NewInventoryOutCancelUsecase(outRepo, &fakeStockBatchRepo{}, newFakeStockBalanceRepo(), &fakeStockMovementRepo{}, allocationRepo, &fakeTxManager{}, &fakeBroadcaster{})

	_, err := uc.Cancel(context.Background(), docID)
	if !errors.Is(err, domain.ErrInvalidStatusTransition) {
		t.Fatalf("expected ErrInvalidStatusTransition, got %v", err)
	}
	if len(allocationRepo.releaseCalls) != 0 {
		t.Fatal("expected no side effects for a rejected cancel")
	}
}

func TestInventoryOutCancelUsecase_Cancel_AlreadyCancelledRejected(t *testing.T) {
	docID := uuid.New()
	outRepo := &fakeInventoryOutRepo{
		lockForUpdateResult: &domain.InventoryOut{ID: docID, Status: domain.DocumentStatusCancelled},
	}
	uc := NewInventoryOutCancelUsecase(outRepo, &fakeStockBatchRepo{}, newFakeStockBalanceRepo(), &fakeStockMovementRepo{}, &fakeStockAllocationRepo{}, &fakeTxManager{}, &fakeBroadcaster{})

	_, err := uc.Cancel(context.Background(), docID)
	if !errors.Is(err, domain.ErrInvalidStatusTransition) {
		t.Fatalf("expected ErrInvalidStatusTransition for double-cancel, got %v", err)
	}
}

func TestInventoryOutCancelUsecase_Cancel_NotFound(t *testing.T) {
	outRepo := &fakeInventoryOutRepo{lockForUpdateErr: domain.ErrNotFound}
	uc := NewInventoryOutCancelUsecase(outRepo, &fakeStockBatchRepo{}, newFakeStockBalanceRepo(), &fakeStockMovementRepo{}, &fakeStockAllocationRepo{}, &fakeTxManager{}, &fakeBroadcaster{})

	_, err := uc.Cancel(context.Background(), uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
