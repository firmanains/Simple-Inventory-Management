package http

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"inventory/backend/internal/domain"
	"inventory/backend/internal/usecase"
)

type fakeInventoryOutRepo struct {
	createErr error

	getByIDResult *domain.InventoryOut
	getByIDErr    error

	listResult []domain.InventoryOut
	listTotal  int
	listErr    error

	lockForUpdateResult *domain.InventoryOut
	lockForUpdateErr    error

	updateErr error
	deleteErr error
}

func (f *fakeInventoryOutRepo) Create(ctx context.Context, out *domain.InventoryOut) error {
	if f.createErr != nil {
		return f.createErr
	}
	out.ID = uuid.New()
	out.Status = domain.DocumentStatusDraft
	out.CreatedAt = time.Now()
	out.UpdatedAt = time.Now()
	for i := range out.Lines {
		out.Lines[i].ID = uuid.New()
	}
	return nil
}

func (f *fakeInventoryOutRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.InventoryOut, error) {
	if f.getByIDErr != nil {
		return nil, f.getByIDErr
	}
	return f.getByIDResult, nil
}

func (f *fakeInventoryOutRepo) List(ctx context.Context, filter domain.DocumentFilter) ([]domain.InventoryOut, int, error) {
	if f.listErr != nil {
		return nil, 0, f.listErr
	}
	return f.listResult, f.listTotal, nil
}

func (f *fakeInventoryOutRepo) Update(ctx context.Context, out *domain.InventoryOut) error {
	return f.updateErr
}

func (f *fakeInventoryOutRepo) Delete(ctx context.Context, id uuid.UUID) error {
	return f.deleteErr
}

func (f *fakeInventoryOutRepo) LockForUpdate(ctx context.Context, id uuid.UUID) (*domain.InventoryOut, error) {
	if f.lockForUpdateErr != nil {
		return nil, f.lockForUpdateErr
	}
	return f.lockForUpdateResult, nil
}

func (f *fakeInventoryOutRepo) MarkPosted(ctx context.Context, id uuid.UUID, postedAt time.Time) error {
	return nil
}

func (f *fakeInventoryOutRepo) MarkCancelled(ctx context.Context, id uuid.UUID, cancelledAt time.Time) error {
	return nil
}

type fakeStockAllocationRepo struct {
	listUnreleasedResult []domain.StockAllocation
	releaseCalls         []uuid.UUID
	listByLineIDsCalls   int
}

func (f *fakeStockAllocationRepo) Create(ctx context.Context, alloc *domain.StockAllocation) error {
	alloc.ID = uuid.New()
	return nil
}

func (f *fakeStockAllocationRepo) ListUnreleasedByInventoryOutLineIDs(ctx context.Context, lineIDs []uuid.UUID) ([]domain.StockAllocation, error) {
	return f.listUnreleasedResult, nil
}

func (f *fakeStockAllocationRepo) ListByInventoryOutLineIDs(ctx context.Context, lineIDs []uuid.UUID) ([]domain.StockAllocation, error) {
	f.listByLineIDsCalls++
	return f.listUnreleasedResult, nil
}

func (f *fakeStockAllocationRepo) Release(ctx context.Context, id uuid.UUID, releasedAt time.Time) error {
	f.releaseCalls = append(f.releaseCalls, id)
	return nil
}

func newTestInventoryOutApp(repo domain.InventoryOutRepository) *fiber.App {
	return newTestInventoryOutAppWithPost(repo, &fakeStockBatchRepo{}, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, &fakeStockAllocationRepo{}, &fakeBroadcaster{})
}

func newTestInventoryOutAppWithPost(
	repo domain.InventoryOutRepository,
	batchRepo domain.StockBatchRepository,
	balanceRepo domain.StockBalanceRepository,
	movementRepo domain.StockMovementRepository,
	allocationRepo domain.StockAllocationRepository,
	broadcaster domain.Broadcaster,
) *fiber.App {
	app := fiber.New()
	h := NewInventoryOutHandler(
		usecase.NewInventoryOutUsecase(repo, allocationRepo, batchRepo, &fakeTxManager{}),
		usecase.NewInventoryOutPostUsecase(repo, batchRepo, balanceRepo, movementRepo, allocationRepo, &fakeTxManager{}, broadcaster),
		usecase.NewInventoryOutCancelUsecase(repo, batchRepo, balanceRepo, movementRepo, allocationRepo, &fakeTxManager{}, broadcaster),
	)
	api := app.Group("/api")
	api.Post("/inventory-outs", h.Create)
	api.Get("/inventory-outs", h.List)
	api.Get("/inventory-outs/:id", h.Get)
	api.Put("/inventory-outs/:id", h.Update)
	api.Delete("/inventory-outs/:id", h.Delete)
	api.Post("/inventory-outs/:id/post", h.Post)
	api.Post("/inventory-outs/:id/cancel", h.Cancel)
	return app
}

func validOutCreateBody(itemID uuid.UUID, warehouseID uuid.UUID, ref string) []byte {
	body, _ := json.Marshal(map[string]any{
		"reference_number": ref,
		"warehouse_id":     warehouseID,
		"doc_date":         "2026-06-01",
		"lines": []map[string]any{
			{"item_id": itemID, "quantity": 5},
		},
	})
	return body
}

func TestInventoryOutHandler_Create(t *testing.T) {
	app := newTestInventoryOutApp(&fakeInventoryOutRepo{})

	body := validOutCreateBody(uuid.New(), uuid.New(), "REF-1")
	req := httptest.NewRequest("POST", "/api/inventory-outs", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}

	var got inventoryOutResponse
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

func TestInventoryOutHandler_Create_ValidationError(t *testing.T) {
	app := newTestInventoryOutApp(&fakeInventoryOutRepo{})

	body, _ := json.Marshal(map[string]any{
		"reference_number": "",
		"warehouse_id":     uuid.New(),
		"doc_date":         "2026-06-01",
		"lines":            []map[string]any{},
	})
	req := httptest.NewRequest("POST", "/api/inventory-outs", bytes.NewReader(body))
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

func TestInventoryOutHandler_Create_DuplicateReference(t *testing.T) {
	app := newTestInventoryOutApp(&fakeInventoryOutRepo{createErr: domain.ErrDuplicateReference})

	body := validOutCreateBody(uuid.New(), uuid.New(), "REF-1")
	req := httptest.NewRequest("POST", "/api/inventory-outs", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusConflict {
		t.Fatalf("expected 409, got %d", resp.StatusCode)
	}
}

func TestInventoryOutHandler_Get(t *testing.T) {
	doc := &domain.InventoryOut{
		ID:              uuid.New(),
		ReferenceNumber: "REF-1",
		WarehouseID:     uuid.New(),
		DocDate:         time.Now(),
		Status:          domain.DocumentStatusDraft,
		Lines:           []domain.InventoryOutLine{{ID: uuid.New(), ItemID: uuid.New(), Quantity: 5}},
	}
	app := newTestInventoryOutApp(&fakeInventoryOutRepo{getByIDResult: doc})

	req := httptest.NewRequest("GET", "/api/inventory-outs/"+doc.ID.String(), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var got inventoryOutResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.ID != doc.ID || len(got.Lines) != 1 {
		t.Fatalf("unexpected response: %+v", got)
	}
}

// TestInventoryOutHandler_Get_Draft_AllocationsEmpty asserts a draft
// document's lines carry an explicit empty allocations array (not the field
// omitted, not null) — PRD.md §7 decision, 2026-07-13 — and that the
// allocation lookup is skipped entirely for drafts (no query needed since
// nothing has posted yet).
func TestInventoryOutHandler_Get_Draft_AllocationsEmpty(t *testing.T) {
	doc := &domain.InventoryOut{
		ID:     uuid.New(),
		Status: domain.DocumentStatusDraft,
		Lines:  []domain.InventoryOutLine{{ID: uuid.New(), ItemID: uuid.New(), Quantity: 5}},
	}
	allocationRepo := &fakeStockAllocationRepo{}
	app := newTestInventoryOutAppWithPost(
		&fakeInventoryOutRepo{getByIDResult: doc},
		&fakeStockBatchRepo{}, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, allocationRepo, &fakeBroadcaster{},
	)

	req := httptest.NewRequest("GET", "/api/inventory-outs/"+doc.ID.String(), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}

	body, _ := io.ReadAll(resp.Body)
	if !bytes.Contains(body, []byte(`"allocations":[]`)) {
		t.Fatalf("expected explicit empty allocations array, got body: %s", body)
	}
	if allocationRepo.listByLineIDsCalls != 0 {
		t.Fatalf("expected allocation lookup to be skipped for draft, got %d calls", allocationRepo.listByLineIDsCalls)
	}
}

// TestInventoryOutHandler_Get_Posted_AllocationsSortedByBatchReceivedAt
// proves the response demonstrates FIFO ordering: allocations come back
// sorted oldest-batch-first regardless of the order the repo returns them in
// (PRD.md §7 decision, 2026-07-13).
func TestInventoryOutHandler_Get_Posted_AllocationsSortedByBatchReceivedAt(t *testing.T) {
	lineID := uuid.New()
	batchOld := uuid.New()
	batchNew := uuid.New()
	doc := &domain.InventoryOut{
		ID:     uuid.New(),
		Status: domain.DocumentStatusPosted,
		Lines:  []domain.InventoryOutLine{{ID: lineID, ItemID: uuid.New(), Quantity: 60}},
	}
	// Deliberately returned newest-batch-first to prove the handler re-sorts.
	allocationRepo := &fakeStockAllocationRepo{listUnreleasedResult: []domain.StockAllocation{
		{InventoryOutLineID: lineID, StockBatchID: batchNew, Quantity: 10},
		{InventoryOutLineID: lineID, StockBatchID: batchOld, Quantity: 50},
	}}
	batchRepo := &fakeStockBatchRepo{lockByIDsResult: []domain.StockBatch{
		{ID: batchNew, ReceivedAt: time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC), UnitCost: 12},
		{ID: batchOld, ReceivedAt: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), UnitCost: 10},
	}}
	app := newTestInventoryOutAppWithPost(
		&fakeInventoryOutRepo{getByIDResult: doc},
		batchRepo, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, allocationRepo, &fakeBroadcaster{},
	)

	req := httptest.NewRequest("GET", "/api/inventory-outs/"+doc.ID.String(), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}

	var got inventoryOutResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.Lines) != 1 || len(got.Lines[0].Allocations) != 2 {
		t.Fatalf("unexpected response: %+v", got)
	}
	allocs := got.Lines[0].Allocations
	if allocs[0].BatchID != batchOld || allocs[0].Quantity != 50 {
		t.Fatalf("expected oldest batch (50 units) first, got: %+v", allocs[0])
	}
	if allocs[1].BatchID != batchNew || allocs[1].Quantity != 10 {
		t.Fatalf("expected newest batch (10 units) second, got: %+v", allocs[1])
	}
	if !allocs[0].BatchReceivedAt.Before(allocs[1].BatchReceivedAt) {
		t.Fatalf("expected allocations sorted by batch_received_at ascending, got: %+v", allocs)
	}
}

// TestInventoryOutHandler_Get_Cancelled_ShowsReleasedAt asserts a cancelled
// document's allocations still appear with released_at populated — the
// audit trail is never hidden (PRD.md §7 decision, 2026-07-13).
func TestInventoryOutHandler_Get_Cancelled_ShowsReleasedAt(t *testing.T) {
	lineID := uuid.New()
	batchID := uuid.New()
	releasedAt := time.Now()
	doc := &domain.InventoryOut{
		ID:     uuid.New(),
		Status: domain.DocumentStatusCancelled,
		Lines:  []domain.InventoryOutLine{{ID: lineID, ItemID: uuid.New(), Quantity: 50}},
	}
	allocationRepo := &fakeStockAllocationRepo{listUnreleasedResult: []domain.StockAllocation{
		{InventoryOutLineID: lineID, StockBatchID: batchID, Quantity: 50, ReleasedAt: &releasedAt},
	}}
	batchRepo := &fakeStockBatchRepo{lockByIDsResult: []domain.StockBatch{
		{ID: batchID, ReceivedAt: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), UnitCost: 10},
	}}
	app := newTestInventoryOutAppWithPost(
		&fakeInventoryOutRepo{getByIDResult: doc},
		batchRepo, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, allocationRepo, &fakeBroadcaster{},
	)

	req := httptest.NewRequest("GET", "/api/inventory-outs/"+doc.ID.String(), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}

	var got inventoryOutResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.Lines) != 1 || len(got.Lines[0].Allocations) != 1 {
		t.Fatalf("unexpected response: %+v", got)
	}
	if got.Lines[0].Allocations[0].ReleasedAt == nil {
		t.Fatalf("expected released_at to be populated for cancelled document, got nil")
	}
}

func TestInventoryOutHandler_Get_NotFound(t *testing.T) {
	app := newTestInventoryOutApp(&fakeInventoryOutRepo{getByIDErr: domain.ErrNotFound})

	req := httptest.NewRequest("GET", "/api/inventory-outs/"+uuid.New().String(), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}

func TestInventoryOutHandler_List(t *testing.T) {
	docs := []domain.InventoryOut{
		{ID: uuid.New(), ReferenceNumber: "REF-1", Status: domain.DocumentStatusDraft, DocDate: time.Now()},
	}
	app := newTestInventoryOutApp(&fakeInventoryOutRepo{listResult: docs, listTotal: 1})

	req := httptest.NewRequest("GET", "/api/inventory-outs?page=1&per_page=20", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var got inventoryOutListResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Total != 1 || len(got.Data) != 1 || got.Page != 1 || got.PerPage != 20 || got.LastPage != 1 {
		t.Fatalf("unexpected list response: %+v", got)
	}
}

func TestInventoryOutHandler_Update(t *testing.T) {
	existing := &domain.InventoryOut{ID: uuid.New(), Status: domain.DocumentStatusDraft}
	app := newTestInventoryOutApp(&fakeInventoryOutRepo{lockForUpdateResult: existing})

	body := validOutCreateBody(uuid.New(), uuid.New(), "REF-2")
	req := httptest.NewRequest("PUT", "/api/inventory-outs/"+existing.ID.String(), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
}

func TestInventoryOutHandler_Update_NonDraft(t *testing.T) {
	existing := &domain.InventoryOut{ID: uuid.New(), Status: domain.DocumentStatusPosted}
	app := newTestInventoryOutApp(&fakeInventoryOutRepo{lockForUpdateResult: existing})

	body := validOutCreateBody(uuid.New(), uuid.New(), "REF-2")
	req := httptest.NewRequest("PUT", "/api/inventory-outs/"+existing.ID.String(), bytes.NewReader(body))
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

func TestInventoryOutHandler_Delete(t *testing.T) {
	existing := &domain.InventoryOut{ID: uuid.New(), Status: domain.DocumentStatusDraft}
	app := newTestInventoryOutApp(&fakeInventoryOutRepo{lockForUpdateResult: existing})

	req := httptest.NewRequest("DELETE", "/api/inventory-outs/"+existing.ID.String(), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusNoContent {
		t.Fatalf("expected 204, got %d", resp.StatusCode)
	}
}

func TestInventoryOutHandler_Delete_NonDraft(t *testing.T) {
	existing := &domain.InventoryOut{ID: uuid.New(), Status: domain.DocumentStatusPosted}
	app := newTestInventoryOutApp(&fakeInventoryOutRepo{lockForUpdateResult: existing})

	req := httptest.NewRequest("DELETE", "/api/inventory-outs/"+existing.ID.String(), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", resp.StatusCode)
	}
}

func TestInventoryOutHandler_Delete_NotFound(t *testing.T) {
	app := newTestInventoryOutApp(&fakeInventoryOutRepo{lockForUpdateErr: domain.ErrNotFound})

	req := httptest.NewRequest("DELETE", "/api/inventory-outs/"+uuid.New().String(), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}
