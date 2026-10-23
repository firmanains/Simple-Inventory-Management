package usecase

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

// InventoryOutPostUsecase implements PRD.md §6.2: posting an Inventory Out
// allocates stock FIFO, scoped to (item, warehouse), oldest batch first. If
// any line can't be fully covered, the whole document is rejected — no
// partial fulfillment, no movement or allocation persisted (the surrounding
// transaction rolls back). The realtime broadcast only happens after that
// transaction commits successfully (PRD.md §3 decision #7).
type InventoryOutPostUsecase struct {
	outRepo        domain.InventoryOutRepository
	batchRepo      domain.StockBatchRepository
	balanceRepo    domain.StockBalanceRepository
	movementRepo   domain.StockMovementRepository
	allocationRepo domain.StockAllocationRepository
	tx             domain.TxManager
	broadcaster    domain.Broadcaster
}

func NewInventoryOutPostUsecase(
	outRepo domain.InventoryOutRepository,
	batchRepo domain.StockBatchRepository,
	balanceRepo domain.StockBalanceRepository,
	movementRepo domain.StockMovementRepository,
	allocationRepo domain.StockAllocationRepository,
	tx domain.TxManager,
	broadcaster domain.Broadcaster,
) *InventoryOutPostUsecase {
	return &InventoryOutPostUsecase{
		outRepo:        outRepo,
		batchRepo:      batchRepo,
		balanceRepo:    balanceRepo,
		movementRepo:   movementRepo,
		allocationRepo: allocationRepo,
		tx:             tx,
		broadcaster:    broadcaster,
	}
}

func (u *InventoryOutPostUsecase) Post(ctx context.Context, id uuid.UUID) (*domain.InventoryOut, error) {
	var result *domain.InventoryOut
	balanceAfter := map[uuid.UUID]int{}
	changeQty := map[uuid.UUID]int{}

	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		doc, err := u.outRepo.LockForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if doc.Status != domain.DocumentStatusDraft {
			return domain.ErrInvalidStatusTransition
		}

		full, err := u.outRepo.GetByID(ctx, id)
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

			// Scoped to (item_id, warehouse_id): batches from another
			// warehouse never enter FIFO consideration, no matter how old
			// (PRD.md §3 decision #3, PLAN.md Phase 8 / TC-05).
			batches, err := u.batchRepo.LockFIFOBatches(ctx, line.ItemID, full.WarehouseID)
			if err != nil {
				return err
			}

			var available int
			for _, b := range batches {
				available += b.RemainingQty
			}
			if available < line.Quantity {
				return &domain.ErrInsufficientStock{Available: available, Requested: line.Quantity}
			}

			remaining := line.Quantity
			for i := range batches {
				if remaining == 0 {
					break
				}
				take := min(batches[i].RemainingQty, remaining)
				if take == 0 {
					continue
				}
				batchID := batches[i].ID

				if err := u.batchRepo.UpdateRemainingQty(ctx, batchID, batches[i].RemainingQty-take); err != nil {
					return err
				}

				alloc := &domain.StockAllocation{InventoryOutLineID: line.ID, StockBatchID: batchID, Quantity: take}
				if err := u.allocationRepo.Create(ctx, alloc); err != nil {
					return err
				}

				movement := &domain.StockMovement{
					ItemID:        line.ItemID,
					WarehouseID:   full.WarehouseID,
					Type:          domain.StockMovementTypeOut,
					Quantity:      take,
					ReferenceType: domain.StockReferenceTypeInventoryOut,
					ReferenceID:   full.ID,
					StockBatchID:  &batchID,
				}
				if err := u.movementRepo.Create(ctx, movement); err != nil {
					return err
				}

				remaining -= take
			}

			if err := u.balanceRepo.AdjustQty(ctx, line.ItemID, full.WarehouseID, -line.Quantity); err != nil {
				return err
			}
			balanceAfter[line.ItemID] -= line.Quantity
			changeQty[line.ItemID] += line.Quantity
		}

		if err := u.outRepo.MarkPosted(ctx, id, time.Now()); err != nil {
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
			ChangeType:      domain.StockMovementTypeOut,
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
