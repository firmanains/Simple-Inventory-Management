package usecase

import (
	"context"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

// StockQueryUsecase serves the read-only stock endpoints (PRD.md §7). It
// depends directly on the repositories it needs rather than routing through
// ItemUsecase/WarehouseUsecase, since those only expose Create/List.
type StockQueryUsecase struct {
	itemRepo      domain.ItemRepository
	warehouseRepo domain.WarehouseRepository
	balanceRepo   domain.StockBalanceRepository
	movementRepo  domain.StockMovementRepository
}

func NewStockQueryUsecase(
	itemRepo domain.ItemRepository,
	warehouseRepo domain.WarehouseRepository,
	balanceRepo domain.StockBalanceRepository,
	movementRepo domain.StockMovementRepository,
) *StockQueryUsecase {
	return &StockQueryUsecase{
		itemRepo:      itemRepo,
		warehouseRepo: warehouseRepo,
		balanceRepo:   balanceRepo,
		movementRepo:  movementRepo,
	}
}

// ItemStockBalance pairs a warehouse with the item's qty in that warehouse.
type ItemStockBalance struct {
	Warehouse domain.Warehouse
	Qty       int
}

// ItemStock is the joined response for GET /api/items/:item_id/stock.
type ItemStock struct {
	Item     domain.Item
	TotalQty int
	Balances []ItemStockBalance
}

func (u *StockQueryUsecase) GetItemStock(ctx context.Context, itemID uuid.UUID) (*ItemStock, error) {
	item, err := u.itemRepo.GetByID(ctx, itemID)
	if err != nil {
		return nil, err
	}

	balances, err := u.balanceRepo.GetByItemID(ctx, itemID)
	if err != nil {
		return nil, err
	}

	result := &ItemStock{Item: *item, Balances: make([]ItemStockBalance, len(balances))}
	for i, b := range balances {
		warehouse, err := u.warehouseRepo.GetByID(ctx, b.WarehouseID)
		if err != nil {
			return nil, err
		}
		result.Balances[i] = ItemStockBalance{Warehouse: *warehouse, Qty: b.Qty}
		result.TotalQty += b.Qty
	}
	return result, nil
}

// WarehouseStockRow pairs an item with its qty in the queried warehouse.
type WarehouseStockRow struct {
	Item domain.Item
	Qty  int
}

func (u *StockQueryUsecase) GetWarehouseStock(ctx context.Context, warehouseID uuid.UUID, page, perPage int) ([]WarehouseStockRow, int, error) {
	if _, err := u.warehouseRepo.GetByID(ctx, warehouseID); err != nil {
		return nil, 0, err
	}

	balances, total, err := u.balanceRepo.GetByWarehouseID(ctx, warehouseID, page, perPage)
	if err != nil {
		return nil, 0, err
	}

	rows := make([]WarehouseStockRow, len(balances))
	for i, b := range balances {
		item, err := u.itemRepo.GetByID(ctx, b.ItemID)
		if err != nil {
			return nil, 0, err
		}
		rows[i] = WarehouseStockRow{Item: *item, Qty: b.Qty}
	}
	return rows, total, nil
}

func (u *StockQueryUsecase) GetItemMovements(ctx context.Context, itemID uuid.UUID, page, perPage int) ([]domain.StockMovement, int, error) {
	if _, err := u.itemRepo.GetByID(ctx, itemID); err != nil {
		return nil, 0, err
	}

	return u.movementRepo.ListByItemID(ctx, itemID, page, perPage)
}
