package postgres

import (
	"context"
	"database/sql"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"inventory/backend/internal/domain"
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

func (r *WarehouseRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Warehouse, error) {
	const query = `
		SELECT id, code, name, created_at, updated_at, deleted_at
		FROM warehouses
		WHERE id = $1 AND deleted_at IS NULL`

	var m warehouseModel
	if err := r.db.GetContext(ctx, &m, query, id); err != nil {
		if err == sql.ErrNoRows {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	w := m.toDomain()
	return &w, nil
}
