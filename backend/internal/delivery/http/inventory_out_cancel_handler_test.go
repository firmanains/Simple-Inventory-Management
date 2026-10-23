package http

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

func TestInventoryOutHandler_Cancel(t *testing.T) {
	docID := uuid.New()
	warehouseID := uuid.New()
	itemID := uuid.New()
	lineID := uuid.New()
	batchID := uuid.New()
	repo := &fakeInventoryOutRepo{
		lockForUpdateResult: &domain.InventoryOut{ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusPosted},
		getByIDResult: &domain.InventoryOut{
			ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusPosted,
			Lines: []domain.InventoryOutLine{{ID: lineID, ItemID: itemID, Quantity: 10}},
		},
	}
	batchRepo := &fakeStockBatchRepo{lockByIDsResult: []domain.StockBatch{{ID: batchID, ItemID: itemID, WarehouseID: warehouseID, RemainingQty: 0}}}
	allocationRepo := &fakeStockAllocationRepo{
		listUnreleasedResult: []domain.StockAllocation{{ID: uuid.New(), InventoryOutLineID: lineID, StockBatchID: batchID, Quantity: 10}},
	}
	broadcaster := &fakeBroadcaster{}
	app := newTestInventoryOutAppWithPost(repo, batchRepo, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, allocationRepo, broadcaster)

	req := httptest.NewRequest("POST", "/api/inventory-outs/"+docID.String()+"/cancel", nil)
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
	if got.Status != string(domain.DocumentStatusCancelled) {
		t.Fatalf("expected status cancelled, got %s", got.Status)
	}
	if len(allocationRepo.releaseCalls) != 1 {
		t.Fatalf("expected 1 allocation released, got %d", len(allocationRepo.releaseCalls))
	}
	if len(broadcaster.events) != 1 {
		t.Fatalf("expected 1 broadcast event, got %d", len(broadcaster.events))
	}
}

func TestInventoryOutHandler_Cancel_NonPosted(t *testing.T) {
	docID := uuid.New()
	repo := &fakeInventoryOutRepo{
		lockForUpdateResult: &domain.InventoryOut{ID: docID, Status: domain.DocumentStatusDraft},
	}
	app := newTestInventoryOutAppWithPost(repo, &fakeStockBatchRepo{}, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, &fakeStockAllocationRepo{}, &fakeBroadcaster{})

	req := httptest.NewRequest("POST", "/api/inventory-outs/"+docID.String()+"/cancel", nil)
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

func TestInventoryOutHandler_Cancel_NotFound(t *testing.T) {
	repo := &fakeInventoryOutRepo{lockForUpdateErr: domain.ErrNotFound}
	app := newTestInventoryOutAppWithPost(repo, &fakeStockBatchRepo{}, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, &fakeStockAllocationRepo{}, &fakeBroadcaster{})

	req := httptest.NewRequest("POST", "/api/inventory-outs/"+uuid.New().String()+"/cancel", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}
