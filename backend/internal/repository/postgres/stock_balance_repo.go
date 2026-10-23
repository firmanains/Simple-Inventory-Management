package postgres

import (
	"context"
	"database/sql"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"inventory/backend/internal/domain"
)

type StockBalanceRepository struct {
	db *sqlx.DB
}

func NewStockBalanceRepository(db *sqlx.DB) *StockBalanceRepository {
	return &StockBalanceRepository{db: db}
}

// EnsureExists upserts a zero-qty row so LockForUpdate always has a row to
// lock, even for an (item, warehouse) pair that has never been posted to
// before (PRD.md §6.3 — the lock only holds rows that are found).
func (r *StockBalanceRepository) EnsureExists(ctx context.Context, itemID, warehouseID uuid.UUID) error {
	q := dbFromCtx(ctx, r.db)
	const query = `
		INSERT INTO stock_balances (item_id, warehouse_id, qty)
		VALUES ($1, $2, 0)
		ON CONFLICT (item_id, warehouse_id) DO NOTHING`
	_, err := q.ExecContext(ctx, query, itemID, warehouseID)
	return err
}

func (r *StockBalanceRepository) LockForUpdate(ctx context.Context, itemID, warehouseID uuid.UUID) (*domain.StockBalance, error) {
	q := dbFromCtx(ctx, r.db)
	const query = `
		SELECT id, item_id, warehouse_id, qty, created_at, updated_at, deleted_at
		FROM stock_balances
		WHERE item_id = $1 AND warehouse_id = $2
		FOR UPDATE`

	var m stockBalanceModel
	if err := q.GetContext(ctx, &m, query, itemID, warehouseID); err != nil {
		if err == sql.ErrNoRows {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	b := m.toDomain()
	return &b, nil
}

func (r *StockBalanceRepository) AdjustQty(ctx context.Context, itemID, warehouseID uuid.UUID, delta int) error {
	q := dbFromCtx(ctx, r.db)
	const query = `
		UPDATE stock_balances
		SET qty = qty + $3, updated_at = now()
		WHERE item_id = $1 AND warehouse_id = $2`
	_, err := q.ExecContext(ctx, query, itemID, warehouseID, delta)
	return err
}

func (r *StockBalanceRepository) GetByItemID(ctx context.Context, itemID uuid.UUID) ([]domain.StockBalance, error) {
	q := dbFromCtx(ctx, r.db)
	const query = `
		SELECT id, item_id, warehouse_id, qty, created_at, updated_at, deleted_at
		FROM stock_balances
		WHERE item_id = $1 AND deleted_at IS NULL
		ORDER BY warehouse_id`

	var models []stockBalanceModel
	if err := q.SelectContext(ctx, &models, query, itemID); err != nil {
		return nil, err
	}
	return toStockBalances(models), nil
}

func (r *StockBalanceRepository) GetByWarehouseID(ctx context.Context, warehouseID uuid.UUID, page, perPage int) ([]domain.StockBalance, int, error) {
	q := dbFromCtx(ctx, r.db)

	var total int
	const countQuery = `SELECT COUNT(*) FROM stock_balances WHERE warehouse_id = $1 AND deleted_at IS NULL`
	if err := q.QueryRowxContext(ctx, countQuery, warehouseID).Scan(&total); err != nil {
		return nil, 0, err
	}

	const query = `
		SELECT id, item_id, warehouse_id, qty, created_at, updated_at, deleted_at
		FROM stock_balances
		WHERE warehouse_id = $1 AND deleted_at IS NULL
		ORDER BY item_id
		LIMIT $2 OFFSET $3`

	var models []stockBalanceModel
	if err := q.SelectContext(ctx, &models, query, warehouseID, perPage, (page-1)*perPage); err != nil {
		return nil, 0, err
	}
	return toStockBalances(models), total, nil
}

func toStockBalances(models []stockBalanceModel) []domain.StockBalance {
	balances := make([]domain.StockBalance, len(models))
	for i, m := range models {
		balances[i] = m.toDomain()
	}
	return balances
}
