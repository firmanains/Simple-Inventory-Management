package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"inventory/backend/internal/domain"
	"inventory/backend/internal/usecase"
)

type fakeStockBatchRepo struct {
	lockFIFOResult              []domain.StockBatch
	lockBySourceInLineIDsResult []domain.StockBatch
	lockByIDsResult             []domain.StockBatch

	updateRemainingQtyCalls []struct {
		id           uuid.UUID
		remainingQty int
	}
	deactivateCalls []uuid.UUID
}

func (f *fakeStockBatchRepo) Create(ctx context.Context, batch *domain.StockBatch) error {
	batch.ID = uuid.New()
	batch.IsActive = true
	return nil
}

func (f *fakeStockBatchRepo) LockFIFOBatches(ctx context.Context, itemID, warehouseID uuid.UUID) ([]domain.StockBatch, error) {
	return f.lockFIFOResult, nil
}

func (f *fakeStockBatchRepo) LockBySourceInLineIDs(ctx context.Context, lineIDs []uuid.UUID) ([]domain.StockBatch, error) {
	return f.lockBySourceInLineIDsResult, nil
}

func (f *fakeStockBatchRepo) LockByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.StockBatch, error) {
	return f.lockByIDsResult, nil
}

func (f *fakeStockBatchRepo) GetByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.StockBatch, error) {
	return f.lockByIDsResult, nil
}

func (f *fakeStockBatchRepo) UpdateRemainingQty(ctx context.Context, id uuid.UUID, remainingQty int) error {
	f.updateRemainingQtyCalls = append(f.updateRemainingQtyCalls, struct {
		id           uuid.UUID
		remainingQty int
	}{id: id, remainingQty: remainingQty})
	return nil
}

func (f *fakeStockBatchRepo) Deactivate(ctx context.Context, id uuid.UUID) error {
	f.deactivateCalls = append(f.deactivateCalls, id)
	return nil
}

type fakeStockBalanceRepo struct{}

func (f *fakeStockBalanceRepo) EnsureExists(ctx context.Context, itemID, warehouseID uuid.UUID) error {
	return nil
}

func (f *fakeStockBalanceRepo) LockForUpdate(ctx context.Context, itemID, warehouseID uuid.UUID) (*domain.StockBalance, error) {
	return &domain.StockBalance{ItemID: itemID, WarehouseID: warehouseID, Qty: 0}, nil
}

func (f *fakeStockBalanceRepo) AdjustQty(ctx context.Context, itemID, warehouseID uuid.UUID, delta int) error {
	return nil
}

func (f *fakeStockBalanceRepo) GetByItemID(ctx context.Context, itemID uuid.UUID) ([]domain.StockBalance, error) {
	return nil, nil
}

func (f *fakeStockBalanceRepo) GetByWarehouseID(ctx context.Context, warehouseID uuid.UUID, page, perPage int) ([]domain.StockBalance, int, error) {
	return nil, 0, nil
}

type fakeStockMovementRepo struct{}

func (f *fakeStockMovementRepo) Create(ctx context.Context, m *domain.StockMovement) error {
	m.ID = uuid.New()
	return nil
}

func (f *fakeStockMovementRepo) ListByItemWarehouse(ctx context.Context, itemID, warehouseID uuid.UUID, page, perPage int) ([]domain.StockMovement, int, error) {
	return nil, 0, nil
}

func (f *fakeStockMovementRepo) ListByItemID(ctx context.Context, itemID uuid.UUID, page, perPage int) ([]domain.StockMovement, int, error) {
	return nil, 0, nil
}

type fakeBroadcaster struct {
	events []domain.StockUpdatedEvent
}

func (f *fakeBroadcaster) Broadcast(ctx context.Context, event domain.StockUpdatedEvent) error {
	f.events = append(f.events, event)
	return nil
}

type fakeTxManager struct{}

func (f *fakeTxManager) WithTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

type fakeInventoryInRepo struct {
	createErr error

	getByIDResult *domain.InventoryIn
	getByIDErr    error

	listResult []domain.InventoryIn
	listTotal  int
	listErr    error

	lockForUpdateResult *domain.InventoryIn
	lockForUpdateErr    error

	updateErr error
	deleteErr error
}

func (f *fakeInventoryInRepo) Create(ctx context.Context, in *domain.InventoryIn) error {
	if f.createErr != nil {
		return f.createErr
	}
	in.ID = uuid.New()
	in.Status = domain.DocumentStatusDraft
	in.CreatedAt = time.Now()
	in.UpdatedAt = time.Now()
	for i := range in.Lines {
		in.Lines[i].ID = uuid.New()
	}
	return nil
}

func (f *fakeInventoryInRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.InventoryIn, error) {
	if f.getByIDErr != nil {
		return nil, f.getByIDErr
	}
	return f.getByIDResult, nil
}

func (f *fakeInventoryInRepo) List(ctx context.Context, filter domain.DocumentFilter) ([]domain.InventoryIn, int, error) {
	if f.listErr != nil {
		return nil, 0, f.listErr
	}
	return f.listResult, f.listTotal, nil
}

func (f *fakeInventoryInRepo) Update(ctx context.Context, in *domain.InventoryIn) error {
	return f.updateErr
}

func (f *fakeInventoryInRepo) Delete(ctx context.Context, id uuid.UUID) error {
	return f.deleteErr
}

func (f *fakeInventoryInRepo) LockForUpdate(ctx context.Context, id uuid.UUID) (*domain.InventoryIn, error) {
	if f.lockForUpdateErr != nil {
		return nil, f.lockForUpdateErr
	}
	return f.lockForUpdateResult, nil
}

func (f *fakeInventoryInRepo) MarkPosted(ctx context.Context, id uuid.UUID, postedAt time.Time) error {
	return nil
}

func (f *fakeInventoryInRepo) MarkCancelled(ctx context.Context, id uuid.UUID, cancelledAt time.Time) error {
	return nil
}

func newTestInventoryInApp(repo domain.InventoryInRepository) *fiber.App {
	return newTestInventoryInAppWithPost(repo, &fakeStockBatchRepo{}, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, &fakeBroadcaster{})
}

func newTestInventoryInAppWithPost(
	repo domain.InventoryInRepository,
	batchRepo domain.StockBatchRepository,
	balanceRepo domain.StockBalanceRepository,
	movementRepo domain.StockMovementRepository,
	broadcaster domain.Broadcaster,
) *fiber.App {
	app := fiber.New()
	h := NewInventoryInHandler(
		usecase.NewInventoryInUsecase(repo, &fakeTxManager{}),
		usecase.NewInventoryInPostUsecase(repo, batchRepo, balanceRepo, movementRepo, &fakeTxManager{}, broadcaster),
		usecase.NewInventoryInCancelUsecase(repo, batchRepo, balanceRepo, movementRepo, &fakeTxManager{}, broadcaster),
	)
	api := app.Group("/api")
	api.Post("/inventory-ins", h.Create)
	api.Get("/inventory-ins", h.List)
	api.Get("/inventory-ins/:id", h.Get)
	api.Put("/inventory-ins/:id", h.Update)
	api.Delete("/inventory-ins/:id", h.Delete)
	api.Post("/inventory-ins/:id/post", h.Post)
	api.Post("/inventory-ins/:id/cancel", h.Cancel)
	return app
}

func validCreateBody(itemID uuid.UUID, warehouseID uuid.UUID, ref string) []byte {
	body, _ := json.Marshal(map[string]any{
		"reference_number": ref,
		"warehouse_id":     warehouseID,
		"doc_date":         "2026-06-01",
		"lines": []map[string]any{
			{"item_id": itemID, "quantity": 10, "unit_cost": 100.5},
		},
	})
	return body
}

func TestInventoryInHandler_Create(t *testing.T) {
	app := newTestInventoryInApp(&fakeInventoryInRepo{})

	body := validCreateBody(uuid.New(), uuid.New(), "REF-1")
	req := httptest.NewRequest("POST", "/api/inventory-ins", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}

	var got inventoryInResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Status != string(domain.DocumentStatusDraft) {
		t.Fatalf("expected status draft, got %s", got.Status)
	}
	if len(got.Lines) != 1 {
		t.Fatalf("expected 1 line, got %d", len(got.Lines))
	}
}

func TestInventoryInHandler_Create_ValidationError(t *testing.T) {
	app := newTestInventoryInApp(&fakeInventoryInRepo{})

	body, _ := json.Marshal(map[string]any{
		"reference_number": "",
		"warehouse_id":     uuid.New(),
		"doc_date":         "2026-06-01",
		"lines":            []map[string]any{},
	})
	req := httptest.NewRequest("POST", "/api/inventory-ins", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}

	var payload errorResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if payload.Error.Code != "VALIDATION_ERROR" {
		t.Fatalf("expected VALIDATION_ERROR, got %s", payload.Error.Code)
	}
}

func TestInventoryInHandler_Create_DuplicateReference(t *testing.T) {
	app := newTestInventoryInApp(&fakeInventoryInRepo{createErr: domain.ErrDuplicateReference})

	body := validCreateBody(uuid.New(), uuid.New(), "REF-1")
	req := httptest.NewRequest("POST", "/api/inventory-ins", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusConflict {
		t.Fatalf("expected 409, got %d", resp.StatusCode)
	}
}

func TestInventoryInHandler_Get(t *testing.T) {
	doc := &domain.InventoryIn{
		ID:              uuid.New(),
		ReferenceNumber: "REF-1",
		WarehouseID:     uuid.New(),
		DocDate:         time.Now(),
		Status:          domain.DocumentStatusDraft,
		Lines:           []domain.InventoryInLine{{ID: uuid.New(), ItemID: uuid.New(), Quantity: 10, UnitCost: 5}},
	}
	app := newTestInventoryInApp(&fakeInventoryInRepo{getByIDResult: doc})

	req := httptest.NewRequest("GET", "/api/inventory-ins/"+doc.ID.String(), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var got inventoryInResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.ID != doc.ID || len(got.Lines) != 1 {
		t.Fatalf("unexpected response: %+v", got)
	}
}

func TestInventoryInHandler_Get_NotFound(t *testing.T) {
	app := newTestInventoryInApp(&fakeInventoryInRepo{getByIDErr: domain.ErrNotFound})

	req := httptest.NewRequest("GET", "/api/inventory-ins/"+uuid.New().String(), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}

func TestInventoryInHandler_List(t *testing.T) {
	docs := []domain.InventoryIn{
		{ID: uuid.New(), ReferenceNumber: "REF-1", Status: domain.DocumentStatusDraft, DocDate: time.Now()},
	}
	app := newTestInventoryInApp(&fakeInventoryInRepo{listResult: docs, listTotal: 1})

	req := httptest.NewRequest("GET", "/api/inventory-ins?page=1&per_page=20", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var got inventoryInListResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Total != 1 || len(got.Data) != 1 || got.Page != 1 || got.PerPage != 20 || got.LastPage != 1 {
		t.Fatalf("unexpected list response: %+v", got)
	}
}

func TestInventoryInHandler_Update(t *testing.T) {
	existing := &domain.InventoryIn{ID: uuid.New(), Status: domain.DocumentStatusDraft}
	app := newTestInventoryInApp(&fakeInventoryInRepo{lockForUpdateResult: existing})

	body := validCreateBody(uuid.New(), uuid.New(), "REF-2")
	req := httptest.NewRequest("PUT", "/api/inventory-ins/"+existing.ID.String(), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
}

func TestInventoryInHandler_Update_NonDraft(t *testing.T) {
	existing := &domain.InventoryIn{ID: uuid.New(), Status: domain.DocumentStatusPosted}
	app := newTestInventoryInApp(&fakeInventoryInRepo{lockForUpdateResult: existing})

	body := validCreateBody(uuid.New(), uuid.New(), "REF-2")
	req := httptest.NewRequest("PUT", "/api/inventory-ins/"+existing.ID.String(), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", resp.StatusCode)
	}

	var payload errorResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if payload.Error.Code != "INVALID_STATUS_TRANSITION" {
		t.Fatalf("expected INVALID_STATUS_TRANSITION, got %s", payload.Error.Code)
	}
}

func TestInventoryInHandler_Delete(t *testing.T) {
	existing := &domain.InventoryIn{ID: uuid.New(), Status: domain.DocumentStatusDraft}
	app := newTestInventoryInApp(&fakeInventoryInRepo{lockForUpdateResult: existing})

	req := httptest.NewRequest("DELETE", "/api/inventory-ins/"+existing.ID.String(), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusNoContent {
		t.Fatalf("expected 204, got %d", resp.StatusCode)
	}
}

func TestInventoryInHandler_Delete_NonDraft(t *testing.T) {
	existing := &domain.InventoryIn{ID: uuid.New(), Status: domain.DocumentStatusPosted}
	app := newTestInventoryInApp(&fakeInventoryInRepo{lockForUpdateResult: existing})

	req := httptest.NewRequest("DELETE", "/api/inventory-ins/"+existing.ID.String(), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", resp.StatusCode)
	}
}

func TestInventoryInHandler_Delete_NotFound(t *testing.T) {
	app := newTestInventoryInApp(&fakeInventoryInRepo{lockForUpdateErr: domain.ErrNotFound})

	req := httptest.NewRequest("DELETE", "/api/inventory-ins/"+uuid.New().String(), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}
