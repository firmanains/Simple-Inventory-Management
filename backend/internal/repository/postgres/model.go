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

type inventoryInModel struct {
	ID              uuid.UUID  `db:"id"`
	ReferenceNumber string     `db:"reference_number"`
	WarehouseID     uuid.UUID  `db:"warehouse_id"`
	DocDate         time.Time  `db:"doc_date"`
	Status          string     `db:"status"`
	Note            *string    `db:"note"`
	PostedAt        *time.Time `db:"posted_at"`
	CancelledAt     *time.Time `db:"cancelled_at"`
	CreatedAt       time.Time  `db:"created_at"`
	UpdatedAt       time.Time  `db:"updated_at"`
	DeletedAt       *time.Time `db:"deleted_at"`
}

func (m inventoryInModel) toDomain() domain.InventoryIn {
	return domain.InventoryIn{
		ID:              m.ID,
		ReferenceNumber: m.ReferenceNumber,
		WarehouseID:     m.WarehouseID,
		DocDate:         m.DocDate,
		Status:          domain.DocumentStatus(m.Status),
		Note:            m.Note,
		PostedAt:        m.PostedAt,
		CancelledAt:     m.CancelledAt,
		CreatedAt:       m.CreatedAt,
		UpdatedAt:       m.UpdatedAt,
		DeletedAt:       m.DeletedAt,
	}
}

type inventoryInLineModel struct {
	ID            uuid.UUID  `db:"id"`
	InventoryInID uuid.UUID  `db:"inventory_in_id"`
	ItemID        uuid.UUID  `db:"item_id"`
	Quantity      int        `db:"quantity"`
	UnitCost      float64    `db:"unit_cost"`
	CreatedAt     time.Time  `db:"created_at"`
	UpdatedAt     time.Time  `db:"updated_at"`
	DeletedAt     *time.Time `db:"deleted_at"`
}

func (m inventoryInLineModel) toDomain() domain.InventoryInLine {
	return domain.InventoryInLine{
		ID:            m.ID,
		InventoryInID: m.InventoryInID,
		ItemID:        m.ItemID,
		Quantity:      m.Quantity,
		UnitCost:      m.UnitCost,
		CreatedAt:     m.CreatedAt,
		UpdatedAt:     m.UpdatedAt,
		DeletedAt:     m.DeletedAt,
	}
}
