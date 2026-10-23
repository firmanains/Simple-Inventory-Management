package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"inventory/backend/internal/domain"
)

type StockAllocationRepository struct {
	db *sqlx.DB
}

func NewStockAllocationRepository(db *sqlx.DB) *StockAllocationRepository {
	return &StockAllocationRepository{db: db}
}

func (r *StockAllocationRepository) Create(ctx context.Context, alloc *domain.StockAllocation) error {
	q := dbFromCtx(ctx, r.db)

	const query = `
		INSERT INTO stock_allocations (inventory_out_line_id, stock_batch_id, quantity)
		VALUES ($1, $2, $3)
		RETURNING id, created_at, updated_at`

	return q.QueryRowxContext(ctx, query, alloc.InventoryOutLineID, alloc.StockBatchID, alloc.Quantity).
		Scan(&alloc.ID, &alloc.CreatedAt, &alloc.UpdatedAt)
}

func (r *StockAllocationRepository) ListUnreleasedByInventoryOutLineIDs(ctx context.Context, lineIDs []uuid.UUID) ([]domain.StockAllocation, error) {
	if len(lineIDs) == 0 {
		return nil, nil
	}
	q := dbFromCtx(ctx, r.db)

	const query = `
		SELECT id, inventory_out_line_id, stock_batch_id, quantity, released_at, created_at, updated_at, deleted_at
		FROM stock_allocations
		WHERE inventory_out_line_id = ANY($1::uuid[]) AND released_at IS NULL`

	var models []stockAllocationModel
	if err := q.SelectContext(ctx, &models, query, pq.Array(uuidsToStrings(lineIDs))); err != nil {
		return nil, err
	}

	allocations := make([]domain.StockAllocation, len(models))
	for i, m := range models {
		allocations[i] = m.toDomain()
	}
	return allocations, nil
}

// ListByInventoryOutLineIDs returns every allocation (released or not) for
// display on the Out detail page (PRD.md §8) — not filtered like
// ListUnreleasedByInventoryOutLineIDs, since a cancelled document should
// still show its historical FIFO split.
func (r *StockAllocationRepository) ListByInventoryOutLineIDs(ctx context.Context, lineIDs []uuid.UUID) ([]domain.StockAllocation, error) {
	if len(lineIDs) == 0 {
		return nil, nil
	}
	q := dbFromCtx(ctx, r.db)

	const query = `
		SELECT id, inventory_out_line_id, stock_batch_id, quantity, released_at, created_at, updated_at, deleted_at
		FROM stock_allocations
		WHERE inventory_out_line_id = ANY($1::uuid[])
		ORDER BY created_at ASC`

	var models []stockAllocationModel
	if err := q.SelectContext(ctx, &models, query, pq.Array(uuidsToStrings(lineIDs))); err != nil {
		return nil, err
	}

	allocations := make([]domain.StockAllocation, len(models))
	for i, m := range models {
		allocations[i] = m.toDomain()
	}
	return allocations, nil
}

func (r *StockAllocationRepository) Release(ctx context.Context, id uuid.UUID, releasedAt time.Time) error {
	q := dbFromCtx(ctx, r.db)
	const query = `UPDATE stock_allocations SET released_at = $2, updated_at = now() WHERE id = $1`
	_, err := q.ExecContext(ctx, query, id, releasedAt)
	return err
}
