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

func TestInventoryInHandler_Post(t *testing.T) {
	docID := uuid.New()
	warehouseID := uuid.New()
	repo := &fakeInventoryInRepo{
		lockForUpdateResult: &domain.InventoryIn{ID: docID, WarehouseID: warehouseID, Status: domain.DocumentStatusDraft},
		getByIDResult: &domain.InventoryIn{
			ID: docID, WarehouseID: warehouseID, DocDate: time.Now(), Status: domain.DocumentStatusDraft,
			Lines: []domain.InventoryInLine{{ID: uuid.New(), ItemID: uuid.New(), Quantity: 10, UnitCost: 5}},
		},
	}
	broadcaster := &fakeBroadcaster{}
	app := newTestInventoryInAppWithPost(repo, &fakeStockBatchRepo{}, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, broadcaster)

	req := httptest.NewRequest("POST", "/api/inventory-ins/"+docID.String()+"/post", nil)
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
	if got.Status != string(domain.DocumentStatusPosted) {
		t.Fatalf("expected status posted, got %s", got.Status)
	}
	if len(broadcaster.events) != 1 {
		t.Fatalf("expected 1 broadcast event, got %d", len(broadcaster.events))
	}
}

func TestInventoryInHandler_Post_NonDraft(t *testing.T) {
	docID := uuid.New()
	repo := &fakeInventoryInRepo{
		lockForUpdateResult: &domain.InventoryIn{ID: docID, Status: domain.DocumentStatusPosted},
	}
	app := newTestInventoryInAppWithPost(repo, &fakeStockBatchRepo{}, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, &fakeBroadcaster{})

	req := httptest.NewRequest("POST", "/api/inventory-ins/"+docID.String()+"/post", nil)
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

func TestInventoryInHandler_Post_NotFound(t *testing.T) {
	repo := &fakeInventoryInRepo{lockForUpdateErr: domain.ErrNotFound}
	app := newTestInventoryInAppWithPost(repo, &fakeStockBatchRepo{}, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{}, &fakeBroadcaster{})

	req := httptest.NewRequest("POST", "/api/inventory-ins/"+uuid.New().String()+"/post", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}
