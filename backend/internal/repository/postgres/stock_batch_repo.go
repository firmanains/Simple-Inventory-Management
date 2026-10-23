package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"inventory/backend/internal/domain"
)

type StockBatchRepository struct {
	db *sqlx.DB
}

func NewStockBatchRepository(db *sqlx.DB) *StockBatchRepository {
	return &StockBatchRepository{db: db}
}

func (r *StockBatchRepository) Create(ctx context.Context, batch *domain.StockBatch) error {
	q := dbFromCtx(ctx, r.db)

	const query = `
		INSERT INTO stock_batches (item_id, warehouse_id, source_in_line_id, initial_qty, remaining_qty, unit_cost, received_at, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, true)
		RETURNING id, is_active, created_at, updated_at`

	return q.QueryRowxContext(ctx, query,
		batch.ItemID, batch.WarehouseID, batch.SourceInLineID, batch.InitialQty, batch.RemainingQty, batch.UnitCost, batch.ReceivedAt,
	).Scan(&batch.ID, &batch.IsActive, &batch.CreatedAt, &batch.UpdatedAt)
}

// LockFIFOBatches selects active batches with remaining stock for
// (itemID, warehouseID), oldest received first with id as a deterministic
// tie-break, locking each row FOR UPDATE (PRD.md §6.2).
func (r *StockBatchRepository) LockFIFOBatches(ctx context.Context, itemID, warehouseID uuid.UUID) ([]domain.StockBatch, error) {
	q := dbFromCtx(ctx, r.db)

	const query = `
		SELECT id, item_id, warehouse_id, source_in_line_id, initial_qty, remaining_qty, unit_cost, received_at, is_active, created_at, updated_at, deleted_at
		FROM stock_batches
		WHERE item_id = $1 AND warehouse_id = $2 AND remaining_qty > 0 AND is_active
		ORDER BY received_at ASC, id ASC
		FOR UPDATE`

	var models []stockBatchModel
	if err := q.SelectContext(ctx, &models, query, itemID, warehouseID); err != nil {
		return nil, err
	}
	return toStockBatches(models), nil
}

func (r *StockBatchRepository) LockBySourceInLineIDs(ctx context.Context, lineIDs []uuid.UUID) ([]domain.StockBatch, error) {
	if len(lineIDs) == 0 {
		return nil, nil
	}
	q := dbFromCtx(ctx, r.db)

	const query = `
		SELECT id, item_id, warehouse_id, source_in_line_id, initial_qty, remaining_qty, unit_cost, received_at, is_active, created_at, updated_at, deleted_at
		FROM stock_batches
		WHERE source_in_line_id = ANY($1::uuid[])
		FOR UPDATE`

	var models []stockBatchModel
	if err := q.SelectContext(ctx, &models, query, pq.Array(uuidsToStrings(lineIDs))); err != nil {
		return nil, err
	}
	return toStockBatches(models), nil
}

func (r *StockBatchRepository) LockByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.StockBatch, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	q := dbFromCtx(ctx, r.db)

	const query = `
		SELECT id, item_id, warehouse_id, source_in_line_id, initial_qty, remaining_qty, unit_cost, received_at, is_active, created_at, updated_at, deleted_at
		FROM stock_batches
		WHERE id = ANY($1::uuid[])
		FOR UPDATE`

	var models []stockBatchModel
	if err := q.SelectContext(ctx, &models, query, pq.Array(uuidsToStrings(ids))); err != nil {
		return nil, err
	}
	return toStockBatches(models), nil
}

// GetByIDs is a non-locking read used by the Inventory Out detail endpoint
// to display batch info (received_at, unit_cost) for each allocation.
func (r *StockBatchRepository) GetByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.StockBatch, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	q := dbFromCtx(ctx, r.db)

	const query = `
		SELECT id, item_id, warehouse_id, source_in_line_id, initial_qty, remaining_qty, unit_cost, received_at, is_active, created_at, updated_at, deleted_at
		FROM stock_batches
		WHERE id = ANY($1::uuid[])`

	var models []stockBatchModel
	if err := q.SelectContext(ctx, &models, query, pq.Array(uuidsToStrings(ids))); err != nil {
		return nil, err
	}
	return toStockBatches(models), nil
}

func (r *StockBatchRepository) UpdateRemainingQty(ctx context.Context, id uuid.UUID, remainingQty int) error {
	q := dbFromCtx(ctx, r.db)
	const query = `UPDATE stock_batches SET remaining_qty = $2, updated_at = now() WHERE id = $1`
	_, err := q.ExecContext(ctx, query, id, remainingQty)
	return err
}

func (r *StockBatchRepository) Deactivate(ctx context.Context, id uuid.UUID) error {
	q := dbFromCtx(ctx, r.db)
	const query = `UPDATE stock_batches SET is_active = false, updated_at = now() WHERE id = $1`
	_, err := q.ExecContext(ctx, query, id)
	return err
}

func toStockBatches(models []stockBatchModel) []domain.StockBatch {
	batches := make([]domain.StockBatch, len(models))
	for i, m := range models {
		batches[i] = m.toDomain()
	}
	return batches
}

func uuidsToStrings(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}
