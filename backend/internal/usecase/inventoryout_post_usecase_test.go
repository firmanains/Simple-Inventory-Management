package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

type releaseCall struct {
	id         uuid.UUID
	releasedAt time.Time
}

type fakeStockAllocationRepo struct {
	createErr error
	created   []domain.StockAllocation

	listUnreleasedResult []domain.StockAllocation
	listUnreleasedErr    error
	listUnreleasedCalls  [][]uuid.UUID

	listByLineIDsResult []domain.StockAllocation
	listByLineIDsErr    error
	listByLineIDsCalls  [][]uuid.UUID

	releaseCalls []releaseCall
}

func (f *fakeStockAllocationRepo) Create(ctx context.Context, alloc *domain.StockAllocation) error {
	if f.createErr != nil {
		return f.createErr
	}
	alloc.ID = uuid.New()
	f.created = append(f.created, *alloc)
	return nil
}

func (f *fakeStockAllocationRepo) ListUnreleasedByInventoryOutLineIDs(ctx context.Context, lineIDs []uuid.UUID) ([]domain.StockAllocation, error) {
	f.listUnreleasedCalls = append(f.listUnreleasedCalls, lineIDs)
	if f.listUnreleasedErr != nil {
		return nil, f.listUnreleasedErr
	}
	return f.listUnreleasedResult, nil
}

func (f *fakeStockAllocationRepo) ListByInventoryOutLineIDs(ctx context.Context, lineIDs []uuid.UUID) ([]domain.StockAllocation, error) {
	f.listByLineIDsCalls = append(f.listByLineIDsCalls, lineIDs)
	if f.listByLineIDsErr != nil {
		return nil, f.listByLineIDsErr
	}
	return f.listByLineIDsResult, nil
}

func (f *fakeStockAllocationRepo) Release(ctx context.Context, id uuid.UUID, releasedAt time.Time) error {
	f.releaseCalls = append(f.releaseCalls, releaseCall{id: id, releasedAt: releasedAt})
	return nil
}

func TestInventoryOutPostUsecase_Post_FIFOAcrossTwoBatches(t *testing.T) {
	docID := uuid.New()
	warehouseID := uuid.New()
	itemID := uuid.New()
	lineID := uuid.New()
	batchA := domain.StockBatch{ID: uuid.New(), RemainingQty: 50, ReceivedAt: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)}
	batchB := domain.StockBatch{ID: uuid.New(), RemainingQty: 30, ReceivedAt: time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)}

	outRepo := &fakeInventoryOutRepo{
		lockForUpdateResult: &domain.InventoryOut{ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusDraft},
		getByIDResult: &domain.InventoryOut{
			ID: docID, WarehouseID: warehouseID, DocDate: time.Now(), Status: domain.DocumentStatusDraft,
			ReferenceNumber: "OUT-001",
			Lines:           []domain.InventoryOutLine{{ID: lineID, ItemID: itemID, Quantity: 60}},
		},
	}
	batchRepo := &fakeStockBatchRepo{lockFIFOResult: []domain.StockBatch{batchA, batchB}}
	movementRepo := &fakeStockMovementRepo{}
	allocationRepo := &fakeStockAllocationRepo{}
	balanceRepo := newFakeStockBalanceRepo()
	balanceRepo.balances[balanceKey{itemID, warehouseID}] = 80
	broadcaster := &fakeBroadcaster{}

	uc := NewInventoryOutPostUsecase(outRepo, batchRepo, balanceRepo, movementRepo, allocationRepo, &fakeTxManager{}, broadcaster)

	result, err := uc.Post(context.Background(), docID)
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if result.Status != domain.DocumentStatusPosted {
		t.Fatalf("expected status posted, got %s", result.Status)
	}

	if len(batchRepo.lockFIFOCalls) != 1 || batchRepo.lockFIFOCalls[0].itemID != itemID || batchRepo.lockFIFOCalls[0].warehouseID != warehouseID {
		t.Fatalf("expected LockFIFOBatches called with (item, warehouse), got %+v", batchRepo.lockFIFOCalls)
	}

	if len(batchRepo.updateRemainingQtyCalls) != 2 {
		t.Fatalf("expected 2 UpdateRemainingQty calls, got %d", len(batchRepo.updateRemainingQtyCalls))
	}
	if batchRepo.updateRemainingQtyCalls[0].id != batchA.ID || batchRepo.updateRemainingQtyCalls[0].remainingQty != 0 {
		t.Fatalf("expected batchA fully consumed (remaining 0), got %+v", batchRepo.updateRemainingQtyCalls[0])
	}
	if batchRepo.updateRemainingQtyCalls[1].id != batchB.ID || batchRepo.updateRemainingQtyCalls[1].remainingQty != 20 {
		t.Fatalf("expected batchB left with remaining 20 (30-10), got %+v", batchRepo.updateRemainingQtyCalls[1])
	}

	if len(allocationRepo.created) != 2 {
		t.Fatalf("expected 2 allocations, got %d", len(allocationRepo.created))
	}
	if allocationRepo.created[0].StockBatchID != batchA.ID || allocationRepo.created[0].Quantity != 50 {
		t.Fatalf("expected allocation of 50 against batchA (oldest first), got %+v", allocationRepo.created[0])
	}
	if allocationRepo.created[1].StockBatchID != batchB.ID || allocationRepo.created[1].Quantity != 10 {
		t.Fatalf("expected allocation of 10 against batchB, got %+v", allocationRepo.created[1])
	}

	if len(movementRepo.created) != 2 {
		t.Fatalf("expected 2 OUT movements (one per batch touched), got %d", len(movementRepo.created))
	}
	for _, m := range movementRepo.created {
		if m.Type != domain.StockMovementTypeOut || m.ReferenceID != docID {
			t.Fatalf("unexpected movement: %+v", m)
		}
	}

	if qty := balanceRepo.balances[balanceKey{itemID, warehouseID}]; qty != 20 {
		t.Fatalf("expected balance 80-60=20, got %d", qty)
	}

	if len(broadcaster.events) != 1 || broadcaster.events[0].Qty != 20 {
		t.Fatalf("expected 1 broadcast event with qty 20, got %+v", broadcaster.events)
	}
	event := broadcaster.events[0]
	if event.ChangeType != domain.StockMovementTypeOut || event.ChangeQuantity != 60 {
		t.Fatalf("unexpected broadcast change: %+v", event)
	}
	if event.ReferenceType != domain.StockReferenceTypeInventoryOut || event.ReferenceID != docID || event.ReferenceNumber != "OUT-001" {
		t.Fatalf("unexpected broadcast reference: %+v", event)
	}
}

func TestInventoryOutPostUsecase_Post_InsufficientStock(t *testing.T) {
	docID := uuid.New()
	warehouseID := uuid.New()
	itemID := uuid.New()

	outRepo := &fakeInventoryOutRepo{
		lockForUpdateResult: &domain.InventoryOut{ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusDraft},
		getByIDResult: &domain.InventoryOut{
			ID: docID, WarehouseID: warehouseID, DocDate: time.Now(), Status: domain.DocumentStatusDraft,
			Lines: []domain.InventoryOutLine{{ID: uuid.New(), ItemID: itemID, Quantity: 100}},
		},
	}
	batchRepo := &fakeStockBatchRepo{lockFIFOResult: []domain.StockBatch{{ID: uuid.New(), RemainingQty: 30}}}
	movementRepo := &fakeStockMovementRepo{}
	allocationRepo := &fakeStockAllocationRepo{}
	balanceRepo := newFakeStockBalanceRepo()
	broadcaster := &fakeBroadcaster{}

	uc := NewInventoryOutPostUsecase(outRepo, batchRepo, balanceRepo, movementRepo, allocationRepo, &fakeTxManager{}, broadcaster)

	_, err := uc.Post(context.Background(), docID)

	var insufficientErr *domain.ErrInsufficientStock
	if !errors.As(err, &insufficientErr) {
		t.Fatalf("expected ErrInsufficientStock, got %v", err)
	}
	if insufficientErr.Available != 30 || insufficientErr.Requested != 100 {
		t.Fatalf("expected available=30 requested=100, got %+v", insufficientErr)
	}

	if len(movementRepo.created) != 0 {
		t.Fatal("expected no movement created on insufficient stock")
	}
	if len(allocationRepo.created) != 0 {
		t.Fatal("expected no allocation created on insufficient stock")
	}
	if len(batchRepo.updateRemainingQtyCalls) != 0 {
		t.Fatal("expected no batch mutation on insufficient stock")
	}
	if len(broadcaster.events) != 0 {
		t.Fatal("expected no broadcast on insufficient stock")
	}
}

func TestInventoryOutPostUsecase_Post_RejectsNonDraft(t *testing.T) {
	docID := uuid.New()
	outRepo := &fakeInventoryOutRepo{
		lockForUpdateResult: &domain.InventoryOut{ID: docID, Status: domain.DocumentStatusPosted},
	}
	uc := NewInventoryOutPostUsecase(outRepo, &fakeStockBatchRepo{}, newFakeStockBalanceRepo(), &fakeStockMovementRepo{}, &fakeStockAllocationRepo{}, &fakeTxManager{}, &fakeBroadcaster{})

	_, err := uc.Post(context.Background(), docID)
	if !errors.Is(err, domain.ErrInvalidStatusTransition) {
		t.Fatalf("expected ErrInvalidStatusTransition, got %v", err)
	}
}

func TestInventoryOutPostUsecase_Post_NotFound(t *testing.T) {
	outRepo := &fakeInventoryOutRepo{lockForUpdateErr: domain.ErrNotFound}
	uc := NewInventoryOutPostUsecase(outRepo, &fakeStockBatchRepo{}, newFakeStockBalanceRepo(), &fakeStockMovementRepo{}, &fakeStockAllocationRepo{}, &fakeTxManager{}, &fakeBroadcaster{})

	_, err := uc.Post(context.Background(), uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
