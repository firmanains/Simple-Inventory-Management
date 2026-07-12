package postgres

import (
	"time"

	"github.com/google/uuid"

	"yubiteck/backend/internal/domain"
)

type warehouseModel struct {
	ID        uuid.UUID  `db:"id"`
	Code      string     `db:"code"`
	Name      string     `db:"name"`
	CreatedAt time.Time  `db:"created_at"`
	UpdatedAt time.Time  `db:"updated_at"`
	DeletedAt *time.Time `db:"deleted_at"`
}

func (m warehouseModel) toDomain() domain.Warehouse {
	return domain.Warehouse{
		ID:        m.ID,
		Code:      m.Code,
		Name:      m.Name,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
		DeletedAt: m.DeletedAt,
	}
}

type itemModel struct {
	ID        uuid.UUID  `db:"id"`
	SKU       string     `db:"sku"`
	Name      string     `db:"name"`
	Unit      string     `db:"unit"`
	CreatedAt time.Time  `db:"created_at"`
	UpdatedAt time.Time  `db:"updated_at"`
	DeletedAt *time.Time `db:"deleted_at"`
}

func (m itemModel) toDomain() domain.Item {
	return domain.Item{
		ID:        m.ID,
		SKU:       m.SKU,
		Name:      m.Name,
		Unit:      m.Unit,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
		DeletedAt: m.DeletedAt,
	}
}
