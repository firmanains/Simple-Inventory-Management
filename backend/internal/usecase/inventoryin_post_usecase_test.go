package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

type balanceKey struct {
	itemID      uuid.UUID
	warehouseID uuid.UUID
}

type fakeStockBalanceRepo struct {
	balances map[balanceKey]int

	ensureExistsErr  error
	lockForUpdateErr error
	adjustQtyErr     error

	getByItemIDResult []domain.StockBalance
	getByItemIDErr    error

	getByWarehouseIDResult []domain.StockBalance
	getByWarehouseIDTotal  int
	getByWarehouseIDErr    error
}

func newFakeStockBalanceRepo() *fakeStockBalanceRepo {
	return &fakeStockBalanceRepo{balances: map[balanceKey]int{}}
}

func (f *fakeStockBalanceRepo) EnsureExists(ctx context.Context, itemID, warehouseID uuid.UUID) error {
	if f.ensureExistsErr != nil {
		return f.ensureExistsErr
	}
	k := balanceKey{itemID, warehouseID}
	if _, ok := f.balances[k]; !ok {
		f.balances[k] = 0
	}
	return nil
}

func (f *fakeStockBalanceRepo) LockForUpdate(ctx context.Context, itemID, warehouseID uuid.UUID) (*domain.StockBalance, error) {
	if f.lockForUpdateErr != nil {
		return nil, f.lockForUpdateErr
	}
	qty := f.balances[balanceKey{itemID, warehouseID}]
	return &domain.StockBalance{ItemID: itemID, WarehouseID: warehouseID, Qty: qty}, nil
}

func (f *fakeStockBalanceRepo) AdjustQty(ctx context.Context, itemID, warehouseID uuid.UUID, delta int) error {
	if f.adjustQtyErr != nil {
		return f.adjustQtyErr
	}
	f.balances[balanceKey{itemID, warehouseID}] += delta
	return nil
}

func (f *fakeStockBalanceRepo) GetByItemID(ctx context.Context, itemID uuid.UUID) ([]domain.StockBalance, error) {
	if f.getByItemIDErr != nil {
		return nil, f.getByItemIDErr
	}
	return f.getByItemIDResult, nil
}

func (f *fakeStockBalanceRepo) GetByWarehouseID(ctx context.Context, warehouseID uuid.UUID, page, perPage int) ([]domain.StockBalance, int, error) {
	if f.getByWarehouseIDErr != nil {
		return nil, 0, f.getByWarehouseIDErr
	}
	return f.getByWarehouseIDResult, f.getByWarehouseIDTotal, nil
}

type updateRemainingQtyCall struct {
	id           uuid.UUID
	remainingQty int
}

type fakeStockBatchRepo struct {
	createErr error
	created   []domain.StockBatch

	lockFIFOResult []domain.StockBatch
	lockFIFOErr    error
	lockFIFOCalls  []struct{ itemID, warehouseID uuid.UUID }

	lockBySourceInLineIDsResult []domain.StockBatch
	lockBySourceInLineIDsErr    error
	lockBySourceInLineIDsCalls  [][]uuid.UUID

	lockByIDsResult []domain.StockBatch
	lockByIDsErr    error
	lockByIDsCalls  [][]uuid.UUID

	getByIDsResult []domain.StockBatch
	getByIDsErr    error
	getByIDsCalls  [][]uuid.UUID

	updateRemainingQtyCalls []updateRemainingQtyCall
	deactivateCalls         []uuid.UUID
}

func (f *fakeStockBatchRepo) Create(ctx context.Context, batch *domain.StockBatch) error {
	if f.createErr != nil {
		return f.createErr
	}
	batch.ID = uuid.New()
	batch.IsActive = true
	f.created = append(f.created, *batch)
	return nil
}

func (f *fakeStockBatchRepo) LockFIFOBatches(ctx context.Context, itemID, warehouseID uuid.UUID) ([]domain.StockBatch, error) {
	f.lockFIFOCalls = append(f.lockFIFOCalls, struct{ itemID, warehouseID uuid.UUID }{itemID, warehouseID})
	if f.lockFIFOErr != nil {
		return nil, f.lockFIFOErr
	}
	return f.lockFIFOResult, nil
}

func (f *fakeStockBatchRepo) LockBySourceInLineIDs(ctx context.Context, lineIDs []uuid.UUID) ([]domain.StockBatch, error) {
	f.lockBySourceInLineIDsCalls = append(f.lockBySourceInLineIDsCalls, lineIDs)
	if f.lockBySourceInLineIDsErr != nil {
		return nil, f.lockBySourceInLineIDsErr
	}
	return f.lockBySourceInLineIDsResult, nil
}

func (f *fakeStockBatchRepo) GetByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.StockBatch, error) {
	f.getByIDsCalls = append(f.getByIDsCalls, ids)
	if f.getByIDsErr != nil {
		return nil, f.getByIDsErr
	}
	return f.getByIDsResult, nil
}

func (f *fakeStockBatchRepo) LockByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.StockBatch, error) {
	f.lockByIDsCalls = append(f.lockByIDsCalls, ids)
	if f.lockByIDsErr != nil {
		return nil, f.lockByIDsErr
	}
	return f.lockByIDsResult, nil
}

func (f *fakeStockBatchRepo) UpdateRemainingQty(ctx context.Context, id uuid.UUID, remainingQty int) error {
	f.updateRemainingQtyCalls = append(f.updateRemainingQtyCalls, updateRemainingQtyCall{id: id, remainingQty: remainingQty})
	return nil
}

func (f *fakeStockBatchRepo) Deactivate(ctx context.Context, id uuid.UUID) error {
	f.deactivateCalls = append(f.deactivateCalls, id)
	return nil
}

type fakeStockMovementRepo struct {
	createErr error
	created   []domain.StockMovement

	listByItemIDResult []domain.StockMovement
	listByItemIDTotal  int
	listByItemIDErr    error
}

func (f *fakeStockMovementRepo) Create(ctx context.Context, m *domain.StockMovement) error {
	if f.createErr != nil {
		return f.createErr
	}
	m.ID = uuid.New()
	f.created = append(f.created, *m)
	return nil
}

func (f *fakeStockMovementRepo) ListByItemWarehouse(ctx context.Context, itemID, warehouseID uuid.UUID, page, perPage int) ([]domain.StockMovement, int, error) {
	return nil, 0, nil
}

func (f *fakeStockMovementRepo) ListByItemID(ctx context.Context, itemID uuid.UUID, page, perPage int) ([]domain.StockMovement, int, error) {
	if f.listByItemIDErr != nil {
		return nil, 0, f.listByItemIDErr
	}
	return f.listByItemIDResult, f.listByItemIDTotal, nil
}

type fakeBroadcaster struct {
	events []domain.StockUpdatedEvent
	err    error
}

func (f *fakeBroadcaster) Broadcast(ctx context.Context, event domain.StockUpdatedEvent) error {
	f.events = append(f.events, event)
	return f.err
}

func TestInventoryInPostUsecase_Post_Success(t *testing.T) {
	docID := uuid.New()
	warehouseID := uuid.New()
	itemID := uuid.New()
	lineID := uuid.New()
	docDate := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	inRepo := &fakeInventoryInRepo{
		lockForUpdateResult: &domain.InventoryIn{ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusDraft},
		getByIDResult: &domain.InventoryIn{
			ID: docID, WarehouseID: warehouseID, DocDate: docDate, Status: domain.DocumentStatusDraft,
			ReferenceNumber: "IN-001",
			Lines:           []domain.InventoryInLine{{ID: lineID, ItemID: itemID, Quantity: 10, UnitCost: 5}},
		},
	}
	batchRepo := &fakeStockBatchRepo{}
	movementRepo := &fakeStockMovementRepo{}
	balanceRepo := newFakeStockBalanceRepo()
	broadcaster := &fakeBroadcaster{}

	uc := NewInventoryInPostUsecase(inRepo, batchRepo, balanceRepo, movementRepo, &fakeTxManager{}, broadcaster)

	result, err := uc.Post(context.Background(), docID)
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if result.Status != domain.DocumentStatusPosted {
		t.Fatalf("expected status posted, got %s", result.Status)
	}
	if inRepo.markPostedCalls != 1 {
		t.Fatalf("expected MarkPosted to be called once, got %d", inRepo.markPostedCalls)
	}

	if len(batchRepo.created) != 1 {
		t.Fatalf("expected 1 batch created, got %d", len(batchRepo.created))
	}
	batch := batchRepo.created[0]
	if batch.ItemID != itemID || batch.WarehouseID != warehouseID || batch.SourceInLineID != lineID {
		t.Fatalf("unexpected batch: %+v", batch)
	}
	if batch.InitialQty != 10 || batch.RemainingQty != 10 || batch.UnitCost != 5 {
		t.Fatalf("unexpected batch quantities: %+v", batch)
	}
	if !batch.ReceivedAt.Equal(docDate) {
		t.Fatalf("expected received_at to be doc_date %v, got %v", docDate, batch.ReceivedAt)
	}

	if len(movementRepo.created) != 1 {
		t.Fatalf("expected 1 movement created, got %d", len(movementRepo.created))
	}
	movement := movementRepo.created[0]
	if movement.Type != domain.StockMovementTypeIn || movement.Quantity != 10 || movement.ReferenceID != docID {
		t.Fatalf("unexpected movement: %+v", movement)
	}
	if movement.StockBatchID == nil || *movement.StockBatchID != batch.ID {
		t.Fatalf("expected movement to reference created batch, got %+v", movement)
	}

	if qty := balanceRepo.balances[balanceKey{itemID, warehouseID}]; qty != 10 {
		t.Fatalf("expected balance qty 10, got %d", qty)
	}

	if len(broadcaster.events) != 1 {
		t.Fatalf("expected 1 broadcast event, got %d", len(broadcaster.events))
	}
	event := broadcaster.events[0]
	if event.ItemID != itemID || event.WarehouseID != warehouseID || event.Qty != 10 {
		t.Fatalf("unexpected broadcast event: %+v", event)
	}
	if event.ChangeType != domain.StockMovementTypeIn || event.ChangeQuantity != 10 {
		t.Fatalf("unexpected broadcast change: %+v", event)
	}
	if event.ReferenceType != domain.StockReferenceTypeInventoryIn || event.ReferenceID != docID || event.ReferenceNumber != "IN-001" {
		t.Fatalf("unexpected broadcast reference: %+v", event)
	}
}

func TestInventoryInPostUsecase_Post_RejectsNonDraft(t *testing.T) {
	docID := uuid.New()
	inRepo := &fakeInventoryInRepo{
		lockForUpdateResult: &domain.InventoryIn{ID: docID, Status: domain.DocumentStatusPosted},
	}
	batchRepo := &fakeStockBatchRepo{}
	movementRepo := &fakeStockMovementRepo{}
	balanceRepo := newFakeStockBalanceRepo()
	broadcaster := &fakeBroadcaster{}

	uc := NewInventoryInPostUsecase(inRepo, batchRepo, balanceRepo, movementRepo, &fakeTxManager{}, broadcaster)

	_, err := uc.Post(context.Background(), docID)
	if !errors.Is(err, domain.ErrInvalidStatusTransition) {
		t.Fatalf("expected ErrInvalidStatusTransition, got %v", err)
	}
	if len(batchRepo.created) != 0 || len(movementRepo.created) != 0 || len(broadcaster.events) != 0 {
		t.Fatal("expected no side effects for a rejected post")
	}
}

func TestInventoryInPostUsecase_Post_NotFound(t *testing.T) {
	inRepo := &fakeInventoryInRepo{lockForUpdateErr: domain.ErrNotFound}
	uc := NewInventoryInPostUsecase(inRepo, &fakeStockBatchRepo{}, newFakeStockBalanceRepo(), &fakeStockMovementRepo{}, &fakeTxManager{}, &fakeBroadcaster{})

	_, err := uc.Post(context.Background(), uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestInventoryInPostUsecase_Post_MultipleLinesSameItemDedupesBroadcast(t *testing.T) {
	docID := uuid.New()
	warehouseID := uuid.New()
	itemID := uuid.New()

	inRepo := &fakeInventoryInRepo{
		lockForUpdateResult: &domain.InventoryIn{ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusDraft},
		getByIDResult: &domain.InventoryIn{
			ID: docID, WarehouseID: warehouseID, DocDate: time.Now(), Status: domain.DocumentStatusDraft,
			Lines: []domain.InventoryInLine{
				{ID: uuid.New(), ItemID: itemID, Quantity: 10, UnitCost: 5},
				{ID: uuid.New(), ItemID: itemID, Quantity: 7, UnitCost: 6},
			},
		},
	}
	balanceRepo := newFakeStockBalanceRepo()
	broadcaster := &fakeBroadcaster{}

	uc := NewInventoryInPostUsecase(inRepo, &fakeStockBatchRepo{}, balanceRepo, &fakeStockMovementRepo{}, &fakeTxManager{}, broadcaster)

	_, err := uc.Post(context.Background(), docID)
	if err != nil {
		t.Fatalf("Post: %v", err)
	}

	if qty := balanceRepo.balances[balanceKey{itemID, warehouseID}]; qty != 17 {
		t.Fatalf("expected aggregated balance qty 17, got %d", qty)
	}
	if len(broadcaster.events) != 1 {
		t.Fatalf("expected exactly 1 broadcast event for repeated (item, warehouse), got %d", len(broadcaster.events))
	}
	if broadcaster.events[0].Qty != 17 {
		t.Fatalf("expected broadcast qty 17, got %d", broadcaster.events[0].Qty)
	}
}

func TestInventoryInPostUsecase_Post_BroadcastErrorDoesNotFailPost(t *testing.T) {
	docID := uuid.New()
	warehouseID := uuid.New()
	itemID := uuid.New()

	inRepo := &fakeInventoryInRepo{
		lockForUpdateResult: &domain.InventoryIn{ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusDraft},
		getByIDResult: &domain.InventoryIn{
			ID: docID, WarehouseID: warehouseID, DocDate: time.Now(), Status: domain.DocumentStatusDraft,
			Lines: []domain.InventoryInLine{{ID: uuid.New(), ItemID: itemID, Quantity: 10, UnitCost: 5}},
		},
	}
	broadcaster := &fakeBroadcaster{err: errors.New("ws hub down")}

	uc := NewInventoryInPostUsecase(inRepo, &fakeStockBatchRepo{}, newFakeStockBalanceRepo(), &fakeStockMovementRepo{}, &fakeTxManager{}, broadcaster)

	result, err := uc.Post(context.Background(), docID)
	if err != nil {
		t.Fatalf("expected Post to succeed despite broadcast failure, got %v", err)
	}
	if result.Status != domain.DocumentStatusPosted {
		t.Fatalf("expected status posted, got %s", result.Status)
	}
}
