package http

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

func TestInventoryOutHandler_Post(t *testing.T) {
	docID := uuid.New()
	warehouseID := uuid.New()
	itemID := uuid.New()
	repo := &fakeInventoryOutRepo{
		lockForUpdateResult: &domain.InventoryOut{ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusDraft},
		getByIDResult: &domain.InventoryOut{
			ID: docID, WarehouseID: warehouseID, DocDate: time.Now(), Status: domain.DocumentStatusDraft,
			Lines: []domain.InventoryOutLine{{ID: uuid.New(), ItemID: itemID, Quantity: 10}},
		},
	}
	batchRepo := &fakeStockBatchRepo{lockFIFOResult: []domain.StockBatch{{ID: uuid.New(), RemainingQty: 10}}}
	broadcaster := &fakeBroadcaster{}
	app := newTestInventoryOutAppWithPost(repo, batchRepo, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, &fakeStockAllocationRepo{}, broadcaster)

	req := httptest.NewRequest("POST", "/api/inventory-outs/"+docID.String()+"/post", nil)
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
	if got.Status != string(domain.DocumentStatusPosted) {
		t.Fatalf("expected status posted, got %s", got.Status)
	}
	if len(broadcaster.events) != 1 {
		t.Fatalf("expected 1 broadcast event, got %d", len(broadcaster.events))
	}
}

func TestInventoryOutHandler_Post_InsufficientStock(t *testing.T) {
	docID := uuid.New()
	warehouseID := uuid.New()
	itemID := uuid.New()
	repo := &fakeInventoryOutRepo{
		lockForUpdateResult: &domain.InventoryOut{ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusDraft},
		getByIDResult: &domain.InventoryOut{
			ID: docID, WarehouseID: warehouseID, DocDate: time.Now(), Status: domain.DocumentStatusDraft,
			Lines: []domain.InventoryOutLine{{ID: uuid.New(), ItemID: itemID, Quantity: 100}},
		},
	}
	batchRepo := &fakeStockBatchRepo{lockFIFOResult: []domain.StockBatch{{ID: uuid.New(), RemainingQty: 10}}}
	app := newTestInventoryOutAppWithPost(repo, batchRepo, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, &fakeStockAllocationRepo{}, &fakeBroadcaster{})

	req := httptest.NewRequest("POST", "/api/inventory-outs/"+docID.String()+"/post", nil)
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
	if payload.Error.Code != "INSUFFICIENT_STOCK" {
		t.Fatalf("expected INSUFFICIENT_STOCK, got %s", payload.Error.Code)
	}
}

func TestInventoryOutHandler_Post_NonDraft(t *testing.T) {
	docID := uuid.New()
	repo := &fakeInventoryOutRepo{
		lockForUpdateResult: &domain.InventoryOut{ID: docID, Status: domain.DocumentStatusPosted},
	}
	app := newTestInventoryOutAppWithPost(repo, &fakeStockBatchRepo{}, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, &fakeStockAllocationRepo{}, &fakeBroadcaster{})

	req := httptest.NewRequest("POST", "/api/inventory-outs/"+docID.String()+"/post", nil)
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

func TestInventoryOutHandler_Post_NotFound(t *testing.T) {
	repo := &fakeInventoryOutRepo{lockForUpdateErr: domain.ErrNotFound}
	app := newTestInventoryOutAppWithPost(repo, &fakeStockBatchRepo{}, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, &fakeStockAllocationRepo{}, &fakeBroadcaster{})

	req := httptest.NewRequest("POST", "/api/inventory-outs/"+uuid.New().String()+"/post", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}
