package usecase

import (
	"context"
	"time"

	"github.com/google/uuid"

	"yubiteck/backend/internal/domain"
)

// InventoryOutUsecase covers the draft lifecycle of Inventory Out documents:
// create/get/list freely, update/delete only while still draft (PRD.md §3
// decision #5, §7 PUT semantics). Mirrors InventoryInUsecase.
type InventoryOutUsecase struct {
	repo domain.InventoryOutRepository
	tx   domain.TxManager
}

func NewInventoryOutUsecase(repo domain.InventoryOutRepository, tx domain.TxManager) *InventoryOutUsecase {
	return &InventoryOutUsecase{repo: repo, tx: tx}
}

func (u *InventoryOutUsecase) Create(ctx context.Context, out *domain.InventoryOut) (*domain.InventoryOut, error) {
	if err := u.repo.Create(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (u *InventoryOutUsecase) Get(ctx context.Context, id uuid.UUID) (*domain.InventoryOut, error) {
	return u.repo.GetByID(ctx, id)
}

func (u *InventoryOutUsecase) List(ctx context.Context, filter domain.DocumentFilter) ([]domain.InventoryOut, int, error) {
	return u.repo.List(ctx, filter)
}

// Update replaces the header fields and all line items of a draft document.
// The status check happens inside the same transaction as the write (lock
// first, then check, then mutate) so a concurrent post can't race a draft
// edit (PRD.md §7, PLAN.md Phase 7).
func (u *InventoryOutUsecase) Update(ctx context.Context, id uuid.UUID, referenceNumber string, warehouseID uuid.UUID, docDate time.Time, note *string, lines []domain.InventoryOutLine) (*domain.InventoryOut, error) {
	var result *domain.InventoryOut
	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		existing, err := u.repo.LockForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if existing.Status != domain.DocumentStatusDraft {
			return domain.ErrInvalidStatusTransition
		}

		existing.ReferenceNumber = referenceNumber
		existing.WarehouseID = warehouseID
		existing.DocDate = docDate
		existing.Note = note
		existing.Lines = lines

		if err := u.repo.Update(ctx, existing); err != nil {
			return err
		}
		result = existing
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// Delete soft-deletes a draft document. Same lock-then-check-then-mutate
// pattern as Update.
func (u *InventoryOutUsecase) Delete(ctx context.Context, id uuid.UUID) error {
	return u.tx.WithTx(ctx, func(ctx context.Context) error {
		existing, err := u.repo.LockForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if existing.Status != domain.DocumentStatusDraft {
			return domain.ErrInvalidStatusTransition
		}
		return u.repo.Delete(ctx, id)
	})
}
