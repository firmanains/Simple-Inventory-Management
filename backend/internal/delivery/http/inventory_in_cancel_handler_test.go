package http

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

func TestInventoryInHandler_Cancel(t *testing.T) {
	docID := uuid.New()
	warehouseID := uuid.New()
	itemID := uuid.New()
	lineID := uuid.New()
	repo := &fakeInventoryInRepo{
		lockForUpdateResult: &domain.InventoryIn{ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusPosted},
		getByIDResult: &domain.InventoryIn{
			ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusPosted,
			Lines: []domain.InventoryInLine{{ID: lineID, ItemID: itemID, Quantity: 10}},
		},
	}
	batchRepo := &fakeStockBatchRepo{
		lockBySourceInLineIDsResult: []domain.StockBatch{{ID: uuid.New(), ItemID: itemID, WarehouseID: warehouseID, SourceInLineID: lineID, InitialQty: 10, RemainingQty: 10}},
	}
	broadcaster := &fakeBroadcaster{}
	app := newTestInventoryInAppWithPost(repo, batchRepo, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, broadcaster)

	req := httptest.NewRequest("POST", "/api/inventory-ins/"+docID.String()+"/cancel", nil)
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
	if got.Status != string(domain.DocumentStatusCancelled) {
		t.Fatalf("expected status cancelled, got %s", got.Status)
	}
	if len(broadcaster.events) != 1 {
		t.Fatalf("expected 1 broadcast event, got %d", len(broadcaster.events))
	}
}

func TestInventoryInHandler_Cancel_NonPosted(t *testing.T) {
	docID := uuid.New()
	repo := &fakeInventoryInRepo{
		lockForUpdateResult: &domain.InventoryIn{ID: docID, Status: domain.DocumentStatusDraft},
	}
	app := newTestInventoryInAppWithPost(repo, &fakeStockBatchRepo{}, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, &fakeBroadcaster{})

	req := httptest.NewRequest("POST", "/api/inventory-ins/"+docID.String()+"/cancel", nil)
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

func TestInventoryInHandler_Cancel_BatchAlreadyConsumed(t *testing.T) {
	docID := uuid.New()
	warehouseID := uuid.New()
	itemID := uuid.New()
	lineID := uuid.New()
	repo := &fakeInventoryInRepo{
		lockForUpdateResult: &domain.InventoryIn{ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusPosted},
		getByIDResult: &domain.InventoryIn{
			ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusPosted,
			Lines: []domain.InventoryInLine{{ID: lineID, ItemID: itemID, Quantity: 10}},
		},
	}
	batchRepo := &fakeStockBatchRepo{
		lockBySourceInLineIDsResult: []domain.StockBatch{{ID: uuid.New(), ItemID: itemID, WarehouseID: warehouseID, SourceInLineID: lineID, InitialQty: 10, RemainingQty: 4}},
	}
	app := newTestInventoryInAppWithPost(repo, batchRepo, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, &fakeBroadcaster{})

	req := httptest.NewRequest("POST", "/api/inventory-ins/"+docID.String()+"/cancel", nil)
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
	if payload.Error.Code != "BATCH_ALREADY_CONSUMED" {
		t.Fatalf("expected BATCH_ALREADY_CONSUMED, got %s", payload.Error.Code)
	}
}

func TestInventoryInHandler_Cancel_NotFound(t *testing.T) {
	repo := &fakeInventoryInRepo{lockForUpdateErr: domain.ErrNotFound}
	app := newTestInventoryInAppWithPost(repo, &fakeStockBatchRepo{}, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, &fakeBroadcaster{})

	req := httptest.NewRequest("POST", "/api/inventory-ins/"+uuid.New().String()+"/cancel", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}
