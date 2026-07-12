package postgres

import (
	"context"

	"github.com/jmoiron/sqlx"

	"yubiteck/backend/internal/domain"
)

type ItemRepository struct {
	db *sqlx.DB
}

func NewItemRepository(db *sqlx.DB) *ItemRepository {
	return &ItemRepository{db: db}
}

func (r *ItemRepository) Create(ctx context.Context, i *domain.Item) error {
	const query = `
		INSERT INTO items (sku, name, unit)
		VALUES ($1, $2, $3)
		RETURNING id, created_at, updated_at`

	err := r.db.QueryRowxContext(ctx, query, i.SKU, i.Name, i.Unit).Scan(&i.ID, &i.CreatedAt, &i.UpdatedAt)
	if isUniqueViolation(err) {
		return domain.ErrDuplicateReference
	}
	return err
}

func (r *ItemRepository) List(ctx context.Context) ([]domain.Item, error) {
	const query = `
		SELECT id, sku, name, unit, created_at, updated_at, deleted_at
		FROM items
		WHERE deleted_at IS NULL
		ORDER BY created_at DESC`

	var models []itemModel
	if err := r.db.SelectContext(ctx, &models, query); err != nil {
		return nil, err
	}

	items := make([]domain.Item, len(models))
	for i, m := range models {
		items[i] = m.toDomain()
	}
	return items, nil
}
