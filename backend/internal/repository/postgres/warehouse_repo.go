package postgres

import (
	"context"

	"github.com/jmoiron/sqlx"

	"yubiteck/backend/internal/domain"
)

type WarehouseRepository struct {
	db *sqlx.DB
}

func NewWarehouseRepository(db *sqlx.DB) *WarehouseRepository {
	return &WarehouseRepository{db: db}
}

func (r *WarehouseRepository) Create(ctx context.Context, w *domain.Warehouse) error {
	const query = `
		INSERT INTO warehouses (code, name)
		VALUES ($1, $2)
		RETURNING id, created_at, updated_at`

	err := r.db.QueryRowxContext(ctx, query, w.Code, w.Name).Scan(&w.ID, &w.CreatedAt, &w.UpdatedAt)
	if isUniqueViolation(err) {
		return domain.ErrDuplicateReference
	}
	return err
}

func (r *WarehouseRepository) List(ctx context.Context) ([]domain.Warehouse, error) {
	const query = `
		SELECT id, code, name, created_at, updated_at, deleted_at
		FROM warehouses
		WHERE deleted_at IS NULL
		ORDER BY created_at DESC`

	var models []warehouseModel
	if err := r.db.SelectContext(ctx, &models, query); err != nil {
		return nil, err
	}

	warehouses := make([]domain.Warehouse, len(models))
	for i, m := range models {
		warehouses[i] = m.toDomain()
	}
	return warehouses, nil
}
