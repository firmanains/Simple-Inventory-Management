package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

func TestInventoryInCancelUsecase_Cancel_Success(t *testing.T) {
	docID := uuid.New()
	warehouseID := uuid.New()
	itemID := uuid.New()
	lineID := uuid.New()
	batch := domain.StockBatch{
		ID: uuid.New(), ItemID: itemID, WarehouseID: warehouseID,
		SourceInLineID: lineID, InitialQty: 10, RemainingQty: 10,
	}

	inRepo := &fakeInventoryInRepo{
		lockForUpdateResult: &domain.InventoryIn{ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusPosted},
		getByIDResult: &domain.InventoryIn{
			ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusPosted,
			ReferenceNumber: "IN-001",
			Lines:           []domain.InventoryInLine{{ID: lineID, ItemID: itemID, Quantity: 10}},
		},
	}
	batchRepo := &fakeStockBatchRepo{lockBySourceInLineIDsResult: []domain.StockBatch{batch}}
	movementRepo := &fakeStockMovementRepo{}
	balanceRepo := newFakeStockBalanceRepo()
	balanceRepo.balances[balanceKey{itemID, warehouseID}] = 10
	broadcaster := &fakeBroadcaster{}

	uc := NewInventoryInCancelUsecase(inRepo, batchRepo, balanceRepo, movementRepo, &fakeTxManager{}, broadcaster)

	result, err := uc.Cancel(context.Background(), docID)
	if err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if result.Status != domain.DocumentStatusCancelled {
		t.Fatalf("expected status cancelled, got %s", result.Status)
	}
	if inRepo.markCancelledCalls != 1 {
		t.Fatalf("expected MarkCancelled to be called once, got %d", inRepo.markCancelledCalls)
	}

	if len(batchRepo.lockBySourceInLineIDsCalls) != 1 || len(batchRepo.lockBySourceInLineIDsCalls[0]) != 1 || batchRepo.lockBySourceInLineIDsCalls[0][0] != lineID {
		t.Fatalf("expected LockBySourceInLineIDs called with [%s], got %+v", lineID, batchRepo.lockBySourceInLineIDsCalls)
	}
	if len(batchRepo.deactivateCalls) != 1 || batchRepo.deactivateCalls[0] != batch.ID {
		t.Fatalf("expected batch to be deactivated, got %+v", batchRepo.deactivateCalls)
	}

	if len(movementRepo.created) != 1 {
		t.Fatalf("expected 1 reversal movement, got %d", len(movementRepo.created))
	}
	movement := movementRepo.created[0]
	if movement.Type != domain.StockMovementTypeReversalIn || movement.Quantity != 10 || movement.ReferenceID != docID {
		t.Fatalf("unexpected movement: %+v", movement)
	}
	if movement.StockBatchID == nil || *movement.StockBatchID != batch.ID {
		t.Fatalf("expected movement to reference deactivated batch, got %+v", movement)
	}

	if qty := balanceRepo.balances[balanceKey{itemID, warehouseID}]; qty != 0 {
		t.Fatalf("expected balance restored to 0, got %d", qty)
	}

	if len(broadcaster.events) != 1 || broadcaster.events[0].Qty != 0 {
		t.Fatalf("unexpected broadcast events: %+v", broadcaster.events)
	}
	event := broadcaster.events[0]
	if event.ChangeType != domain.StockMovementTypeReversalIn || event.ChangeQuantity != 10 {
		t.Fatalf("unexpected broadcast change: %+v", event)
	}
	if event.ReferenceType != domain.StockReferenceTypeInventoryIn || event.ReferenceID != docID || event.ReferenceNumber != "IN-001" {
		t.Fatalf("unexpected broadcast reference: %+v", event)
	}
}

func TestInventoryInCancelUsecase_Cancel_RejectsNonPosted(t *testing.T) {
	docID := uuid.New()
	inRepo := &fakeInventoryInRepo{
		lockForUpdateResult: &domain.InventoryIn{ID: docID, Status: domain.DocumentStatusDraft},
	}
	batchRepo := &fakeStockBatchRepo{}
	uc := NewInventoryInCancelUsecase(inRepo, batchRepo, newFakeStockBalanceRepo(), &fakeStockMovementRepo{}, &fakeTxManager{}, &fakeBroadcaster{})

	_, err := uc.Cancel(context.Background(), docID)
	if !errors.Is(err, domain.ErrInvalidStatusTransition) {
		t.Fatalf("expected ErrInvalidStatusTransition, got %v", err)
	}
	if len(batchRepo.deactivateCalls) != 0 {
		t.Fatal("expected no side effects for a rejected cancel")
	}
}

func TestInventoryInCancelUsecase_Cancel_AlreadyCancelledRejected(t *testing.T) {
	docID := uuid.New()
	inRepo := &fakeInventoryInRepo{
		lockForUpdateResult: &domain.InventoryIn{ID: docID, Status: domain.DocumentStatusCancelled},
	}
	uc := NewInventoryInCancelUsecase(inRepo, &fakeStockBatchRepo{}, newFakeStockBalanceRepo(), &fakeStockMovementRepo{}, &fakeTxManager{}, &fakeBroadcaster{})

	_, err := uc.Cancel(context.Background(), docID)
	if !errors.Is(err, domain.ErrInvalidStatusTransition) {
		t.Fatalf("expected ErrInvalidStatusTransition for double-cancel, got %v", err)
	}
}

func TestInventoryInCancelUsecase_Cancel_BatchAlreadyConsumedRejectsWithNoSideEffects(t *testing.T) {
	docID := uuid.New()
	warehouseID := uuid.New()
	itemID := uuid.New()
	lineID := uuid.New()
	consumedBatch := domain.StockBatch{
		ID: uuid.New(), ItemID: itemID, WarehouseID: warehouseID,
		SourceInLineID: lineID, InitialQty: 10, RemainingQty: 4,
	}

	inRepo := &fakeInventoryInRepo{
		lockForUpdateResult: &domain.InventoryIn{ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusPosted},
		getByIDResult: &domain.InventoryIn{
			ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusPosted,
			Lines: []domain.InventoryInLine{{ID: lineID, ItemID: itemID, Quantity: 10}},
		},
	}
	batchRepo := &fakeStockBatchRepo{lockBySourceInLineIDsResult: []domain.StockBatch{consumedBatch}}
	movementRepo := &fakeStockMovementRepo{}
	balanceRepo := newFakeStockBalanceRepo()
	balanceRepo.balances[balanceKey{itemID, warehouseID}] = 4
	broadcaster := &fakeBroadcaster{}

	uc := NewInventoryInCancelUsecase(inRepo, batchRepo, balanceRepo, movementRepo, &fakeTxManager{}, broadcaster)

	_, err := uc.Cancel(context.Background(), docID)
	if !errors.Is(err, domain.ErrBatchAlreadyConsumed) {
		t.Fatalf("expected ErrBatchAlreadyConsumed, got %v", err)
	}

	if len(batchRepo.deactivateCalls) != 0 {
		t.Fatalf("expected no batch deactivated on rollback, got %+v", batchRepo.deactivateCalls)
	}
	if len(movementRepo.created) != 0 {
		t.Fatal("expected no reversal movement on rollback")
	}
	if qty := balanceRepo.balances[balanceKey{itemID, warehouseID}]; qty != 4 {
		t.Fatalf("expected balance unchanged at 4, got %d", qty)
	}
	if inRepo.markCancelledCalls != 0 {
		t.Fatal("expected MarkCancelled not called on rollback")
	}
	if len(broadcaster.events) != 0 {
		t.Fatal("expected no broadcast on rollback")
	}
}

func TestInventoryInCancelUsecase_Cancel_NotFound(t *testing.T) {
	inRepo := &fakeInventoryInRepo{lockForUpdateErr: domain.ErrNotFound}
	uc := NewInventoryInCancelUsecase(inRepo, &fakeStockBatchRepo{}, newFakeStockBalanceRepo(), &fakeStockMovementRepo{}, &fakeTxManager{}, &fakeBroadcaster{})

	_, err := uc.Cancel(context.Background(), uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestInventoryInCancelUsecase_Cancel_MultipleBatchesAggregateBroadcast(t *testing.T) {
	docID := uuid.New()
	warehouseID := uuid.New()
	itemID := uuid.New()
	line1 := uuid.New()
	line2 := uuid.New()
	batch1 := domain.StockBatch{ID: uuid.New(), ItemID: itemID, WarehouseID: warehouseID, SourceInLineID: line1, InitialQty: 10, RemainingQty: 10}
	batch2 := domain.StockBatch{ID: uuid.New(), ItemID: itemID, WarehouseID: warehouseID, SourceInLineID: line2, InitialQty: 7, RemainingQty: 7}

	inRepo := &fakeInventoryInRepo{
		lockForUpdateResult: &domain.InventoryIn{ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusPosted},
		getByIDResult: &domain.InventoryIn{
			ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusPosted,
			Lines: []domain.InventoryInLine{
				{ID: line1, ItemID: itemID, Quantity: 10},
				{ID: line2, ItemID: itemID, Quantity: 7},
			},
		},
	}
	batchRepo := &fakeStockBatchRepo{lockBySourceInLineIDsResult: []domain.StockBatch{batch1, batch2}}
	balanceRepo := newFakeStockBalanceRepo()
	balanceRepo.balances[balanceKey{itemID, warehouseID}] = 17
	broadcaster := &fakeBroadcaster{}

	uc := NewInventoryInCancelUsecase(inRepo, batchRepo, balanceRepo, &fakeStockMovementRepo{}, &fakeTxManager{}, broadcaster)

	_, err := uc.Cancel(context.Background(), docID)
	if err != nil {
		t.Fatalf("Cancel: %v", err)
	}

	if qty := balanceRepo.balances[balanceKey{itemID, warehouseID}]; qty != 0 {
		t.Fatalf("expected balance restored to 0, got %d", qty)
	}
	if len(broadcaster.events) != 1 || broadcaster.events[0].Qty != 0 {
		t.Fatalf("expected exactly 1 aggregated broadcast event with qty 0, got %+v", broadcaster.events)
	}
}
