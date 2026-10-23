package http

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"inventory/backend/internal/domain"
	"inventory/backend/internal/usecase"
)

type fakeStockItemRepo struct {
	itemsByID map[uuid.UUID]domain.Item
}

func (f *fakeStockItemRepo) Create(ctx context.Context, i *domain.Item) error { return nil }
func (f *fakeStockItemRepo) List(ctx context.Context) ([]domain.Item, error)  { return nil, nil }
func (f *fakeStockItemRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Item, error) {
	if item, ok := f.itemsByID[id]; ok {
		return &item, nil
	}
	return nil, domain.ErrNotFound
}

type fakeStockWarehouseRepo struct {
	warehousesByID map[uuid.UUID]domain.Warehouse
}

func (f *fakeStockWarehouseRepo) Create(ctx context.Context, w *domain.Warehouse) error { return nil }
func (f *fakeStockWarehouseRepo) List(ctx context.Context) ([]domain.Warehouse, error) {
	return nil, nil
}
func (f *fakeStockWarehouseRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Warehouse, error) {
	if w, ok := f.warehousesByID[id]; ok {
		return &w, nil
	}
	return nil, domain.ErrNotFound
}

type fakeStockBalanceQueryRepo struct {
	byItemID      []domain.StockBalance
	byWarehouseID []domain.StockBalance
	total         int
}

func (f *fakeStockBalanceQueryRepo) EnsureExists(ctx context.Context, itemID, warehouseID uuid.UUID) error {
	return nil
}
func (f *fakeStockBalanceQueryRepo) LockForUpdate(ctx context.Context, itemID, warehouseID uuid.UUID) (*domain.StockBalance, error) {
	return nil, nil
}
func (f *fakeStockBalanceQueryRepo) AdjustQty(ctx context.Context, itemID, warehouseID uuid.UUID, delta int) error {
	return nil
}
func (f *fakeStockBalanceQueryRepo) GetByItemID(ctx context.Context, itemID uuid.UUID) ([]domain.StockBalance, error) {
	return f.byItemID, nil
}
func (f *fakeStockBalanceQueryRepo) GetByWarehouseID(ctx context.Context, warehouseID uuid.UUID, page, perPage int) ([]domain.StockBalance, int, error) {
	return f.byWarehouseID, f.total, nil
}

type fakeStockMovementQueryRepo struct {
	movements []domain.StockMovement
	total     int
}

func (f *fakeStockMovementQueryRepo) Create(ctx context.Context, m *domain.StockMovement) error {
	return nil
}
func (f *fakeStockMovementQueryRepo) ListByItemWarehouse(ctx context.Context, itemID, warehouseID uuid.UUID, page, perPage int) ([]domain.StockMovement, int, error) {
	return nil, 0, nil
}
func (f *fakeStockMovementQueryRepo) ListByItemID(ctx context.Context, itemID uuid.UUID, page, perPage int) ([]domain.StockMovement, int, error) {
	return f.movements, f.total, nil
}

func newTestStockApp(itemRepo domain.ItemRepository, warehouseRepo domain.WarehouseRepository, balanceRepo domain.StockBalanceRepository, movementRepo domain.StockMovementRepository) *fiber.App {
	app := fiber.New()
	h := NewStockHandler(usecase.NewStockQueryUsecase(itemRepo, warehouseRepo, balanceRepo, movementRepo))
	app.Get("/api/items/:item_id/stock", h.GetItemStock)
	app.Get("/api/items/:item_id/stock/movements", h.GetItemMovements)
	app.Get("/api/warehouses/:warehouse_id/stock", h.GetWarehouseStock)
	return app
}

func TestStockHandler_GetItemStock(t *testing.T) {
	item := domain.Item{ID: uuid.New(), SKU: "SKU-1", Name: "Widget"}
	wh := domain.Warehouse{ID: uuid.New(), Code: "WH-A"}
	itemRepo := &fakeStockItemRepo{itemsByID: map[uuid.UUID]domain.Item{item.ID: item}}
	warehouseRepo := &fakeStockWarehouseRepo{warehousesByID: map[uuid.UUID]domain.Warehouse{wh.ID: wh}}
	balanceRepo := &fakeStockBalanceQueryRepo{byItemID: []domain.StockBalance{{ItemID: item.ID, WarehouseID: wh.ID, Qty: 10}}}

	app := newTestStockApp(itemRepo, warehouseRepo, balanceRepo, &fakeStockMovementQueryRepo{})

	req := httptest.NewRequest("GET", "/api/items/"+item.ID.String()+"/stock", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var got itemStockResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.TotalQty != 10 || len(got.Balances) != 1 {
		t.Fatalf("unexpected response: %+v", got)
	}
}

func TestStockHandler_GetItemStock_NotFound(t *testing.T) {
	app := newTestStockApp(&fakeStockItemRepo{}, &fakeStockWarehouseRepo{}, &fakeStockBalanceQueryRepo{}, &fakeStockMovementQueryRepo{})

	req := httptest.NewRequest("GET", "/api/items/"+uuid.New().String()+"/stock", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}

func TestStockHandler_GetWarehouseStock(t *testing.T) {
	item := domain.Item{ID: uuid.New(), SKU: "SKU-1", Name: "Widget"}
	wh := domain.Warehouse{ID: uuid.New(), Code: "WH-A"}
	itemRepo := &fakeStockItemRepo{itemsByID: map[uuid.UUID]domain.Item{item.ID: item}}
	warehouseRepo := &fakeStockWarehouseRepo{warehousesByID: map[uuid.UUID]domain.Warehouse{wh.ID: wh}}
	balanceRepo := &fakeStockBalanceQueryRepo{
		byWarehouseID: []domain.StockBalance{{ItemID: item.ID, WarehouseID: wh.ID, Qty: 10}},
		total:         1,
	}

	app := newTestStockApp(itemRepo, warehouseRepo, balanceRepo, &fakeStockMovementQueryRepo{})

	req := httptest.NewRequest("GET", "/api/warehouses/"+wh.ID.String()+"/stock", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var got warehouseStockListResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Total != 1 || len(got.Data) != 1 || got.Page != 1 || got.PerPage != 20 || got.LastPage != 1 {
		t.Fatalf("unexpected response: %+v", got)
	}
}

func TestStockHandler_GetWarehouseStock_NotFound(t *testing.T) {
	app := newTestStockApp(&fakeStockItemRepo{}, &fakeStockWarehouseRepo{}, &fakeStockBalanceQueryRepo{}, &fakeStockMovementQueryRepo{})

	req := httptest.NewRequest("GET", "/api/warehouses/"+uuid.New().String()+"/stock", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}

func TestStockHandler_GetItemMovements(t *testing.T) {
	item := domain.Item{ID: uuid.New(), SKU: "SKU-1", Name: "Widget"}
	itemRepo := &fakeStockItemRepo{itemsByID: map[uuid.UUID]domain.Item{item.ID: item}}
	movementRepo := &fakeStockMovementQueryRepo{
		movements: []domain.StockMovement{{ID: uuid.New(), ItemID: item.ID, Type: domain.StockMovementTypeIn, Quantity: 5}},
		total:     1,
	}

	app := newTestStockApp(itemRepo, &fakeStockWarehouseRepo{}, &fakeStockBalanceQueryRepo{}, movementRepo)

	req := httptest.NewRequest("GET", "/api/items/"+item.ID.String()+"/stock/movements", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var got stockMovementListResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Total != 1 || len(got.Data) != 1 {
		t.Fatalf("unexpected response: %+v", got)
	}
}

func TestStockHandler_GetItemMovements_NotFound(t *testing.T) {
	app := newTestStockApp(&fakeStockItemRepo{}, &fakeStockWarehouseRepo{}, &fakeStockBalanceQueryRepo{}, &fakeStockMovementQueryRepo{})

	req := httptest.NewRequest("GET", "/api/items/"+uuid.New().String()+"/stock/movements", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}

func TestStockHandler_GetWarehouseStock_InvalidPage(t *testing.T) {
	app := newTestStockApp(&fakeStockItemRepo{}, &fakeStockWarehouseRepo{}, &fakeStockBalanceQueryRepo{}, &fakeStockMovementQueryRepo{})

	req := httptest.NewRequest("GET", "/api/warehouses/"+uuid.New().String()+"/stock?page=0", nil)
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
