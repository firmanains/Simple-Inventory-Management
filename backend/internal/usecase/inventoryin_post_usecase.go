package usecase

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

// InventoryInPostUsecase implements PRD.md §6.1: posting an Inventory In
// births one stock batch per line, records one IN movement per batch, and
// bumps the (item, warehouse) balance — all inside one transaction. The
// realtime broadcast only happens after that transaction commits
// successfully (PRD.md §3 decision #7).
type InventoryInPostUsecase struct {
	inRepo       domain.InventoryInRepository
	batchRepo    domain.StockBatchRepository
	balanceRepo  domain.StockBalanceRepository
	movementRepo domain.StockMovementRepository
	tx           domain.TxManager
	broadcaster  domain.Broadcaster
}

func NewInventoryInPostUsecase(
	inRepo domain.InventoryInRepository,
	batchRepo domain.StockBatchRepository,
	balanceRepo domain.StockBalanceRepository,
	movementRepo domain.StockMovementRepository,
	tx domain.TxManager,
	broadcaster domain.Broadcaster,
) *InventoryInPostUsecase {
	return &InventoryInPostUsecase{
		inRepo:       inRepo,
		batchRepo:    batchRepo,
		balanceRepo:  balanceRepo,
		movementRepo: movementRepo,
		tx:           tx,
		broadcaster:  broadcaster,
	}
}

func (u *InventoryInPostUsecase) Post(ctx context.Context, id uuid.UUID) (*domain.InventoryIn, error) {
	var result *domain.InventoryIn
	balanceAfter := map[uuid.UUID]int{}
	changeQty := map[uuid.UUID]int{}

	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		doc, err := u.inRepo.LockForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if doc.Status != domain.DocumentStatusDraft {
			return domain.ErrInvalidStatusTransition
		}

		full, err := u.inRepo.GetByID(ctx, id)
		if err != nil {
			return err
		}

		for _, line := range full.Lines {
			if err := u.balanceRepo.EnsureExists(ctx, line.ItemID, full.WarehouseID); err != nil {
				return err
			}
			bal, err := u.balanceRepo.LockForUpdate(ctx, line.ItemID, full.WarehouseID)
			if err != nil {
				return err
			}
			if _, seen := balanceAfter[line.ItemID]; !seen {
				balanceAfter[line.ItemID] = bal.Qty
			}

			batch := &domain.StockBatch{
				ItemID:         line.ItemID,
				WarehouseID:    full.WarehouseID,
				SourceInLineID: line.ID,
				InitialQty:     line.Quantity,
				RemainingQty:   line.Quantity,
				UnitCost:       line.UnitCost,
				ReceivedAt:     full.DocDate,
			}
			if err := u.batchRepo.Create(ctx, batch); err != nil {
				return err
			}

			movement := &domain.StockMovement{
				ItemID:        line.ItemID,
				WarehouseID:   full.WarehouseID,
				Type:          domain.StockMovementTypeIn,
				Quantity:      line.Quantity,
				ReferenceType: domain.StockReferenceTypeInventoryIn,
				ReferenceID:   full.ID,
				StockBatchID:  &batch.ID,
			}
			if err := u.movementRepo.Create(ctx, movement); err != nil {
				return err
			}

			if err := u.balanceRepo.AdjustQty(ctx, line.ItemID, full.WarehouseID, line.Quantity); err != nil {
				return err
			}
			balanceAfter[line.ItemID] += line.Quantity
			changeQty[line.ItemID] += line.Quantity
		}

		if err := u.inRepo.MarkPosted(ctx, id, time.Now()); err != nil {
			return err
		}

		full.Status = domain.DocumentStatusPosted
		result = full
		return nil
	})
	if err != nil {
		return nil, err
	}

	now := time.Now()
	for itemID, qty := range balanceAfter {
		event := domain.StockUpdatedEvent{
			ItemID:          itemID,
			WarehouseID:     result.WarehouseID,
			Qty:             qty,
			ChangeType:      domain.StockMovementTypeIn,
			ChangeQuantity:  changeQty[itemID],
			ReferenceType:   domain.StockReferenceTypeInventoryIn,
			ReferenceID:     result.ID,
			ReferenceNumber: result.ReferenceNumber,
			OccurredAt:      now,
		}
		if err := u.broadcaster.Broadcast(ctx, event); err != nil {
			slog.ErrorContext(ctx, "failed to broadcast stock update", "error", err, "item_id", itemID, "warehouse_id", result.WarehouseID)
		}
	}

	return result, nil
}
