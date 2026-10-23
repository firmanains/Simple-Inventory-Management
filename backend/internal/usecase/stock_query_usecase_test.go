package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

func TestStockQueryUsecase_GetItemStock(t *testing.T) {
	item := domain.Item{ID: uuid.New(), SKU: "SKU-1", Name: "Widget"}
	whA := domain.Warehouse{ID: uuid.New(), Code: "WH-A"}
	whB := domain.Warehouse{ID: uuid.New(), Code: "WH-B"}

	itemRepo := &fakeItemRepo{itemsByID: map[uuid.UUID]domain.Item{item.ID: item}}
	warehouseRepo := &fakeWarehouseRepo{warehousesByID: map[uuid.UUID]domain.Warehouse{whA.ID: whA, whB.ID: whB}}
	balanceRepo := &fakeStockBalanceRepo{getByItemIDResult: []domain.StockBalance{
		{ItemID: item.ID, WarehouseID: whA.ID, Qty: 5},
		{ItemID: item.ID, WarehouseID: whB.ID, Qty: 8},
	}}
	uc := NewStockQueryUsecase(itemRepo, warehouseRepo, balanceRepo, &fakeStockMovementRepo{})

	result, err := uc.GetItemStock(context.Background(), item.ID)
	if err != nil {
		t.Fatalf("GetItemStock: %v", err)
	}
	if result.Item.ID != item.ID {
		t.Fatalf("unexpected item: %+v", result.Item)
	}
	if result.TotalQty != 13 {
		t.Fatalf("expected total_qty 13, got %d", result.TotalQty)
	}
	if len(result.Balances) != 2 {
		t.Fatalf("expected 2 balances, got %d", len(result.Balances))
	}
}

func TestStockQueryUsecase_GetItemStock_NotFound(t *testing.T) {
	uc := NewStockQueryUsecase(&fakeItemRepo{}, &fakeWarehouseRepo{}, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{})

	_, err := uc.GetItemStock(context.Background(), uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestStockQueryUsecase_GetWarehouseStock(t *testing.T) {
	warehouse := domain.Warehouse{ID: uuid.New(), Code: "WH-A"}
	itemA := domain.Item{ID: uuid.New(), SKU: "SKU-A"}
	itemB := domain.Item{ID: uuid.New(), SKU: "SKU-B"}

	itemRepo := &fakeItemRepo{itemsByID: map[uuid.UUID]domain.Item{itemA.ID: itemA, itemB.ID: itemB}}
	warehouseRepo := &fakeWarehouseRepo{warehousesByID: map[uuid.UUID]domain.Warehouse{warehouse.ID: warehouse}}
	balanceRepo := &fakeStockBalanceRepo{
		getByWarehouseIDResult: []domain.StockBalance{
			{ItemID: itemA.ID, WarehouseID: warehouse.ID, Qty: 5},
			{ItemID: itemB.ID, WarehouseID: warehouse.ID, Qty: 8},
		},
		getByWarehouseIDTotal: 2,
	}
	uc := NewStockQueryUsecase(itemRepo, warehouseRepo, balanceRepo, &fakeStockMovementRepo{})

	rows, total, err := uc.GetWarehouseStock(context.Background(), warehouse.ID, 1, 20)
	if err != nil {
		t.Fatalf("GetWarehouseStock: %v", err)
	}
	if total != 2 || len(rows) != 2 {
		t.Fatalf("expected 2 rows (total 2), got %d rows (total %d)", len(rows), total)
	}
	if rows[0].Item.ID != itemA.ID || rows[0].Qty != 5 {
		t.Fatalf("unexpected row 0: %+v", rows[0])
	}
}

func TestStockQueryUsecase_GetWarehouseStock_NotFound(t *testing.T) {
	uc := NewStockQueryUsecase(&fakeItemRepo{}, &fakeWarehouseRepo{}, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{})

	_, _, err := uc.GetWarehouseStock(context.Background(), uuid.New(), 1, 20)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestStockQueryUsecase_GetItemMovements(t *testing.T) {
	item := domain.Item{ID: uuid.New(), SKU: "SKU-1"}
	itemRepo := &fakeItemRepo{itemsByID: map[uuid.UUID]domain.Item{item.ID: item}}
	movementRepo := &fakeStockMovementRepo{
		listByItemIDResult: []domain.StockMovement{
			{ID: uuid.New(), ItemID: item.ID, Type: domain.StockMovementTypeIn, Quantity: 10},
		},
		listByItemIDTotal: 1,
	}
	uc := NewStockQueryUsecase(itemRepo, &fakeWarehouseRepo{}, &fakeStockBalanceRepo{}, movementRepo)

	movements, total, err := uc.GetItemMovements(context.Background(), item.ID, 1, 20)
	if err != nil {
		t.Fatalf("GetItemMovements: %v", err)
	}
	if total != 1 || len(movements) != 1 {
		t.Fatalf("expected 1 movement (total 1), got %d (total %d)", len(movements), total)
	}
}

func TestStockQueryUsecase_GetItemMovements_NotFound(t *testing.T) {
	uc := NewStockQueryUsecase(&fakeItemRepo{}, &fakeWarehouseRepo{}, &fakeStockBalanceRepo{}, &fakeStockMovementRepo{})

	_, _, err := uc.GetItemMovements(context.Background(), uuid.New(), 1, 20)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
