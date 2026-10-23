package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"inventory/backend/internal/domain"
)

type StockMovementRepository struct {
	db *sqlx.DB
}

func NewStockMovementRepository(db *sqlx.DB) *StockMovementRepository {
	return &StockMovementRepository{db: db}
}

// Create is the only write method on this repository — stock_movements is
// an append-only ledger, there is deliberately no Update or Delete
// (PRD.md §4.10).
func (r *StockMovementRepository) Create(ctx context.Context, m *domain.StockMovement) error {
	q := dbFromCtx(ctx, r.db)

	const query = `
		INSERT INTO stock_movements (item_id, warehouse_id, type, quantity, reference_type, reference_id, stock_batch_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at`

	return q.QueryRowxContext(ctx, query,
		m.ItemID, m.WarehouseID, string(m.Type), m.Quantity, string(m.ReferenceType), m.ReferenceID, m.StockBatchID,
	).Scan(&m.ID, &m.CreatedAt)
}

func (r *StockMovementRepository) ListByItemWarehouse(ctx context.Context, itemID, warehouseID uuid.UUID, page, perPage int) ([]domain.StockMovement, int, error) {
	q := dbFromCtx(ctx, r.db)

	var total int
	const countQuery = `SELECT COUNT(*) FROM stock_movements WHERE item_id = $1 AND warehouse_id = $2`
	if err := q.QueryRowxContext(ctx, countQuery, itemID, warehouseID).Scan(&total); err != nil {
		return nil, 0, err
	}

	const query = `
		SELECT id, item_id, warehouse_id, type, quantity, reference_type, reference_id, stock_batch_id, created_at
		FROM stock_movements
		WHERE item_id = $1 AND warehouse_id = $2
		ORDER BY created_at DESC
		LIMIT $3 OFFSET $4`

	var models []stockMovementModel
	if err := q.SelectContext(ctx, &models, query, itemID, warehouseID, perPage, (page-1)*perPage); err != nil {
		return nil, 0, err
	}

	movements := make([]domain.StockMovement, len(models))
	for i, m := range models {
		movements[i] = m.toDomain()
	}
	return movements, total, nil
}

func (r *StockMovementRepository) ListByItemID(ctx context.Context, itemID uuid.UUID, page, perPage int) ([]domain.StockMovement, int, error) {
	q := dbFromCtx(ctx, r.db)

	var total int
	const countQuery = `SELECT COUNT(*) FROM stock_movements WHERE item_id = $1`
	if err := q.QueryRowxContext(ctx, countQuery, itemID).Scan(&total); err != nil {
		return nil, 0, err
	}

	const query = `
		SELECT id, item_id, warehouse_id, type, quantity, reference_type, reference_id, stock_batch_id, created_at
		FROM stock_movements
		WHERE item_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3`

	var models []stockMovementModel
	if err := q.SelectContext(ctx, &models, query, itemID, perPage, (page-1)*perPage); err != nil {
		return nil, 0, err
	}

	movements := make([]domain.StockMovement, len(models))
	for i, m := range models {
		movements[i] = m.toDomain()
	}
	return movements, total, nil
}
