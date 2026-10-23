package usecase

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

// InventoryOutCancelUsecase implements PRD.md §6.5: cancelling a posted
// Inventory Out releases every allocation it made back to the exact batch
// it was consumed from (PRD.md §3 decision #2) — never the newest/oldest
// batch, never a fresh FIFO run — records one REVERSAL_OUT movement per
// batch touched, and restores the (item, warehouse) balance, all inside one
// transaction.
type InventoryOutCancelUsecase struct {
	outRepo        domain.InventoryOutRepository
	batchRepo      domain.StockBatchRepository
	balanceRepo    domain.StockBalanceRepository
	movementRepo   domain.StockMovementRepository
	allocationRepo domain.StockAllocationRepository
	tx             domain.TxManager
	broadcaster    domain.Broadcaster
}

func NewInventoryOutCancelUsecase(
	outRepo domain.InventoryOutRepository,
	batchRepo domain.StockBatchRepository,
	balanceRepo domain.StockBalanceRepository,
	movementRepo domain.StockMovementRepository,
	allocationRepo domain.StockAllocationRepository,
	tx domain.TxManager,
	broadcaster domain.Broadcaster,
) *InventoryOutCancelUsecase {
	return &InventoryOutCancelUsecase{
		outRepo:        outRepo,
		batchRepo:      batchRepo,
		balanceRepo:    balanceRepo,
		movementRepo:   movementRepo,
		allocationRepo: allocationRepo,
		tx:             tx,
		broadcaster:    broadcaster,
	}
}

func (u *InventoryOutCancelUsecase) Cancel(ctx context.Context, id uuid.UUID) (*domain.InventoryOut, error) {
	var result *domain.InventoryOut
	balanceAfter := map[uuid.UUID]int{}
	changeQty := map[uuid.UUID]int{}

	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		doc, err := u.outRepo.LockForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if doc.Status != domain.DocumentStatusPosted {
			return domain.ErrInvalidStatusTransition
		}

		full, err := u.outRepo.GetByID(ctx, id)
		if err != nil {
			return err
		}

		// Lock order stays dokumen → stock_balances → stock_batches
		// (PRD.md §6, anti-deadlock): the balance lock only needs the
		// doc's lines, so it happens before allocations/batches are read.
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

		allocations, err := u.allocationRepo.ListUnreleasedByInventoryOutLineIDs(ctx, lineIDs)
		if err != nil {
			return err
		}

		var batchIDs []uuid.UUID
		seenBatch := map[uuid.UUID]struct{}{}
		for _, a := range allocations {
			if _, seen := seenBatch[a.StockBatchID]; seen {
				continue
			}
			seenBatch[a.StockBatchID] = struct{}{}
			batchIDs = append(batchIDs, a.StockBatchID)
		}

		batches, err := u.batchRepo.LockByIDs(ctx, batchIDs)
		if err != nil {
			return err
		}
		batchByID := make(map[uuid.UUID]domain.StockBatch, len(batches))
		for _, b := range batches {
			batchByID[b.ID] = b
		}

		restoreQty := map[uuid.UUID]int{}
		for _, a := range allocations {
			restoreQty[a.StockBatchID] += a.Quantity
			if err := u.allocationRepo.Release(ctx, a.ID, time.Now()); err != nil {
				return err
			}
		}

		for _, batchID := range batchIDs {
			batch := batchByID[batchID]
			qty := restoreQty[batchID]

			if err := u.batchRepo.UpdateRemainingQty(ctx, batchID, batch.RemainingQty+qty); err != nil {
				return err
			}

			movement := &domain.StockMovement{
				ItemID:        batch.ItemID,
				WarehouseID:   batch.WarehouseID,
				Type:          domain.StockMovementTypeReversalOut,
				Quantity:      qty,
				ReferenceType: domain.StockReferenceTypeInventoryOut,
				ReferenceID:   full.ID,
				StockBatchID:  &batchID,
			}
			if err := u.movementRepo.Create(ctx, movement); err != nil {
				return err
			}

			if err := u.balanceRepo.AdjustQty(ctx, batch.ItemID, batch.WarehouseID, qty); err != nil {
				return err
			}
			balanceAfter[batch.ItemID] += qty
			changeQty[batch.ItemID] += qty
		}

		if err := u.outRepo.MarkCancelled(ctx, id, time.Now()); err != nil {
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
			ChangeType:      domain.StockMovementTypeReversalOut,
			ChangeQuantity:  changeQty[itemID],
			ReferenceType:   domain.StockReferenceTypeInventoryOut,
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
