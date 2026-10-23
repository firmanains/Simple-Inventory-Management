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

func TestInventoryInCancelUsecase_CancelFlow_Success(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	inRepo := NewInventoryInRepository(db)
	batchRepo := NewStockBatchRepository(db)
	balanceRepo := NewStockBalanceRepository(db)
	movementRepo := NewStockMovementRepository(db)

	postUC := usecase.NewInventoryInPostUsecase(inRepo, batchRepo, balanceRepo, movementRepo, NewTxManager(db), &countingBroadcaster{})
	in := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 10, UnitCost: 5}}}
	if err := inRepo.Create(ctx, in); err != nil {
		t.Fatalf("create in: %v", err)
	}
	if _, err := postUC.Post(ctx, in.ID); err != nil {
		t.Fatalf("post in: %v", err)
	}

	batchesBefore, err := batchRepo.LockBySourceInLineIDs(ctx, []uuid.UUID{in.Lines[0].ID})
	if err != nil || len(batchesBefore) != 1 {
		t.Fatalf("expected 1 batch born from post, got %+v err=%v", batchesBefore, err)
	}
	batchID := batchesBefore[0].ID

	movementsBefore, _, err := movementRepo.ListByItemWarehouse(ctx, item.ID, w.ID, 1, 100)
	if err != nil {
		t.Fatalf("ListByItemWarehouse before: %v", err)
	}
	var originalInMovement domain.StockMovement
	for _, m := range movementsBefore {
		if m.Type == domain.StockMovementTypeIn {
			originalInMovement = m
		}
	}
	if originalInMovement.ID == uuid.Nil {
		t.Fatal("expected to find the original IN movement")
	}

	broadcaster := &countingBroadcaster{}
	cancelUC := usecase.NewInventoryInCancelUsecase(inRepo, batchRepo, balanceRepo, movementRepo, NewTxManager(db), broadcaster)

	result, err := cancelUC.Cancel(ctx, in.ID)
	if err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if result.Status != domain.DocumentStatusCancelled {
		t.Fatalf("expected status cancelled, got %s", result.Status)
	}

	batchesAfter, err := batchRepo.LockByIDs(ctx, []uuid.UUID{batchID})
	if err != nil || len(batchesAfter) != 1 || batchesAfter[0].IsActive {
		t.Fatalf("expected batch deactivated, got %+v err=%v", batchesAfter, err)
	}
	if batchesAfter[0].RemainingQty != 10 {
		t.Fatalf("expected remaining_qty untouched at 10 (audit trail), got %d", batchesAfter[0].RemainingQty)
	}

	bal, err := balanceRepo.LockForUpdate(ctx, item.ID, w.ID)
	if err != nil || bal.Qty != 0 {
		t.Fatalf("expected balance restored to 0, got %+v err=%v", bal, err)
	}

	movementsAfter, totalAfter, err := movementRepo.ListByItemWarehouse(ctx, item.ID, w.ID, 1, 100)
	if err != nil {
		t.Fatalf("ListByItemWarehouse after: %v", err)
	}
	if totalAfter != len(movementsBefore)+1 {
		t.Fatalf("expected exactly 1 new movement row (REVERSAL_IN) added, before=%d after=%d", len(movementsBefore), totalAfter)
	}
	var reversal *domain.StockMovement
	for i, m := range movementsAfter {
		if m.Type == domain.StockMovementTypeReversalIn {
			reversal = &movementsAfter[i]
		}
		// Append-only: the original IN row must be byte-for-byte unchanged.
		if m.ID == originalInMovement.ID {
			if m.Type != originalInMovement.Type || m.Quantity != originalInMovement.Quantity || !m.CreatedAt.Equal(originalInMovement.CreatedAt) {
				t.Fatalf("original IN movement row was mutated: before=%+v after=%+v", originalInMovement, m)
			}
		}
	}
	if reversal == nil {
		t.Fatal("expected a REVERSAL_IN movement")
	}
	if reversal.Quantity != 10 || reversal.StockBatchID == nil || *reversal.StockBatchID != batchID {
		t.Fatalf("unexpected reversal movement: %+v", reversal)
	}

	if len(broadcaster.events) != 1 || broadcaster.events[0].Qty != 0 {
		t.Fatalf("unexpected broadcast events: %+v", broadcaster.events)
	}
}

func TestInventoryInCancelUsecase_CancelFlow_BatchAlreadyConsumedRollsBackEverything(t *testing.T) {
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

	_, totalBefore, err := movementRepo.ListByItemWarehouse(ctx, item.ID, w.ID, 1, 100)
	if err != nil {
		t.Fatalf("ListByItemWarehouse before: %v", err)
	}

	broadcaster := &countingBroadcaster{}
	cancelUC := usecase.NewInventoryInCancelUsecase(inRepo, batchRepo, balanceRepo, movementRepo, NewTxManager(db), broadcaster)

	_, err = cancelUC.Cancel(ctx, in.ID)
	if !errors.Is(err, domain.ErrBatchAlreadyConsumed) {
		t.Fatalf("expected ErrBatchAlreadyConsumed, got %v", err)
	}

	doc, err := inRepo.GetByID(ctx, in.ID)
	if err != nil || doc.Status != domain.DocumentStatusPosted {
		t.Fatalf("expected doc status to remain posted, got %+v err=%v", doc, err)
	}

	batches, err := batchRepo.LockBySourceInLineIDs(ctx, []uuid.UUID{in.Lines[0].ID})
	if err != nil || len(batches) != 1 || !batches[0].IsActive || batches[0].RemainingQty != 15 {
		t.Fatalf("expected batch untouched (active, remaining 15), got %+v err=%v", batches, err)
	}

	bal, err := balanceRepo.LockForUpdate(ctx, item.ID, w.ID)
	if err != nil || bal.Qty != 15 {
		t.Fatalf("expected balance unchanged at 15, got %+v err=%v", bal, err)
	}

	_, totalAfter, err := movementRepo.ListByItemWarehouse(ctx, item.ID, w.ID, 1, 100)
	if err != nil {
		t.Fatalf("ListByItemWarehouse after: %v", err)
	}
	if totalAfter != totalBefore {
		t.Fatalf("expected no new movement rows on rollback, before=%d after=%d", totalBefore, totalAfter)
	}

	if len(broadcaster.events) != 0 {
		t.Fatal("expected no broadcast on rejected cancel")
	}
}

func TestInventoryInCancelUsecase_CancelFlow_DoubleCancelRejected(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	inRepo := NewInventoryInRepository(db)
	batchRepo := NewStockBatchRepository(db)
	balanceRepo := NewStockBalanceRepository(db)
	movementRepo := NewStockMovementRepository(db)

	postUC := usecase.NewInventoryInPostUsecase(inRepo, batchRepo, balanceRepo, movementRepo, NewTxManager(db), &countingBroadcaster{})
	in := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 10, UnitCost: 5}}}
	if err := inRepo.Create(ctx, in); err != nil {
		t.Fatalf("create in: %v", err)
	}
	if _, err := postUC.Post(ctx, in.ID); err != nil {
		t.Fatalf("post in: %v", err)
	}

	cancelUC := usecase.NewInventoryInCancelUsecase(inRepo, batchRepo, balanceRepo, movementRepo, NewTxManager(db), &countingBroadcaster{})
	if _, err := cancelUC.Cancel(ctx, in.ID); err != nil {
		t.Fatalf("first cancel: %v", err)
	}

	_, err := cancelUC.Cancel(ctx, in.ID)
	if !errors.Is(err, domain.ErrInvalidStatusTransition) {
		t.Fatalf("expected ErrInvalidStatusTransition on double-cancel, got %v", err)
	}
}

func TestInventoryInCancelUsecase_CancelFlow_DraftRejected(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	inRepo := NewInventoryInRepository(db)
	batchRepo := NewStockBatchRepository(db)
	balanceRepo := NewStockBalanceRepository(db)
	movementRepo := NewStockMovementRepository(db)

	in := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 10, UnitCost: 5}}}
	if err := inRepo.Create(ctx, in); err != nil {
		t.Fatalf("create in: %v", err)
	}

	cancelUC := usecase.NewInventoryInCancelUsecase(inRepo, batchRepo, balanceRepo, movementRepo, NewTxManager(db), &countingBroadcaster{})
	_, err := cancelUC.Cancel(ctx, in.ID)
	if !errors.Is(err, domain.ErrInvalidStatusTransition) {
		t.Fatalf("expected ErrInvalidStatusTransition for cancelling a draft, got %v", err)
	}
}
