package usecase

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

// InventoryInCancelUsecase implements PRD.md §6.4: cancelling a posted
// Inventory In deactivates every batch it gave birth to, records one
// REVERSAL_IN movement per batch, and rolls back the (item, warehouse)
// balance — all inside one transaction. Rejected outright, with nothing
// changed, if any of those batches has already been partially or fully
// consumed (PRD.md §3 decision #1) — that would either go negative or
// corrupt an already-posted Out's allocations.
type InventoryInCancelUsecase struct {
	inRepo       domain.InventoryInRepository
	batchRepo    domain.StockBatchRepository
	balanceRepo  domain.StockBalanceRepository
	movementRepo domain.StockMovementRepository
	tx           domain.TxManager
	broadcaster  domain.Broadcaster
}

func NewInventoryInCancelUsecase(
	inRepo domain.InventoryInRepository,
	batchRepo domain.StockBatchRepository,
	balanceRepo domain.StockBalanceRepository,
	movementRepo domain.StockMovementRepository,
	tx domain.TxManager,
	broadcaster domain.Broadcaster,
) *InventoryInCancelUsecase {
	return &InventoryInCancelUsecase{
		inRepo:       inRepo,
		batchRepo:    batchRepo,
		balanceRepo:  balanceRepo,
		movementRepo: movementRepo,
		tx:           tx,
		broadcaster:  broadcaster,
	}
}

func (u *InventoryInCancelUsecase) Cancel(ctx context.Context, id uuid.UUID) (*domain.InventoryIn, error) {
	var result *domain.InventoryIn
	balanceAfter := map[uuid.UUID]int{}
	changeQty := map[uuid.UUID]int{}

	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		doc, err := u.inRepo.LockForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if doc.Status != domain.DocumentStatusPosted {
			return domain.ErrInvalidStatusTransition
		}

		full, err := u.inRepo.GetByID(ctx, id)
		if err != nil {
			return err
		}

		// Lock order stays dokumen → stock_balances → stock_batches
		// (PRD.md §6, anti-deadlock) even though the balance lock only
		// needs the doc's lines, not the batches yet.
		for _, line := range full.Lines {
			if _, seen := balanceAfter[line.ItemID]; seen {
				continue
			}
			bal, err := u.balanceRepo.LockForUpdate(ctx, line.ItemID, full.WarehouseID)
			if err != nil {
				return err
			}
			balanceAfter[line.ItemID] = bal.Qty
		}

		lineIDs := make([]uuid.UUID, len(full.Lines))
		for i, line := range full.Lines {
			lineIDs[i] = line.ID
		}

		batches, err := u.batchRepo.LockBySourceInLineIDs(ctx, lineIDs)
		if err != nil {
			return err
		}

		for _, b := range batches {
			if b.RemainingQty < b.InitialQty {
				return domain.ErrBatchAlreadyConsumed
			}
		}

		for _, b := range batches {
			if err := u.batchRepo.Deactivate(ctx, b.ID); err != nil {
				return err
			}

			movement := &domain.StockMovement{
				ItemID:        b.ItemID,
				WarehouseID:   b.WarehouseID,
				Type:          domain.StockMovementTypeReversalIn,
				Quantity:      b.InitialQty,
				ReferenceType: domain.StockReferenceTypeInventoryIn,
				ReferenceID:   full.ID,
				StockBatchID:  &b.ID,
			}
			if err := u.movementRepo.Create(ctx, movement); err != nil {
				return err
			}

			if err := u.balanceRepo.AdjustQty(ctx, b.ItemID, b.WarehouseID, -b.InitialQty); err != nil {
				return err
			}
			balanceAfter[b.ItemID] -= b.InitialQty
			changeQty[b.ItemID] += b.InitialQty
		}

		if err := u.inRepo.MarkCancelled(ctx, id, time.Now()); err != nil {
			return err
		}

		full.Status = domain.DocumentStatusCancelled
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
			ChangeType:      domain.StockMovementTypeReversalIn,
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
