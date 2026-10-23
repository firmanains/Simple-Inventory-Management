package postgres

import (
	"time"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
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

type inventoryOutModel struct {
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

func (m inventoryOutModel) toDomain() domain.InventoryOut {
	return domain.InventoryOut{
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

type inventoryOutLineModel struct {
	ID             uuid.UUID  `db:"id"`
	InventoryOutID uuid.UUID  `db:"inventory_out_id"`
	ItemID         uuid.UUID  `db:"item_id"`
	Quantity       int        `db:"quantity"`
	CreatedAt      time.Time  `db:"created_at"`
	UpdatedAt      time.Time  `db:"updated_at"`
	DeletedAt      *time.Time `db:"deleted_at"`
}

func (m inventoryOutLineModel) toDomain() domain.InventoryOutLine {
	return domain.InventoryOutLine{
		ID:             m.ID,
		InventoryOutID: m.InventoryOutID,
		ItemID:         m.ItemID,
		Quantity:       m.Quantity,
		CreatedAt:      m.CreatedAt,
		UpdatedAt:      m.UpdatedAt,
		DeletedAt:      m.DeletedAt,
	}
}

type stockAllocationModel struct {
	ID                 uuid.UUID  `db:"id"`
	InventoryOutLineID uuid.UUID  `db:"inventory_out_line_id"`
	StockBatchID       uuid.UUID  `db:"stock_batch_id"`
	Quantity           int        `db:"quantity"`
	ReleasedAt         *time.Time `db:"released_at"`
	CreatedAt          time.Time  `db:"created_at"`
	UpdatedAt          time.Time  `db:"updated_at"`
	DeletedAt          *time.Time `db:"deleted_at"`
}

func (m stockAllocationModel) toDomain() domain.StockAllocation {
	return domain.StockAllocation{
		ID:                 m.ID,
		InventoryOutLineID: m.InventoryOutLineID,
		StockBatchID:       m.StockBatchID,
		Quantity:           m.Quantity,
		ReleasedAt:         m.ReleasedAt,
		CreatedAt:          m.CreatedAt,
		UpdatedAt:          m.UpdatedAt,
		DeletedAt:          m.DeletedAt,
	}
}

type stockBatchModel struct {
	ID             uuid.UUID  `db:"id"`
	ItemID         uuid.UUID  `db:"item_id"`
	WarehouseID    uuid.UUID  `db:"warehouse_id"`
	SourceInLineID uuid.UUID  `db:"source_in_line_id"`
	InitialQty     int        `db:"initial_qty"`
	RemainingQty   int        `db:"remaining_qty"`
	UnitCost       float64    `db:"unit_cost"`
	ReceivedAt     time.Time  `db:"received_at"`
	IsActive       bool       `db:"is_active"`
	CreatedAt      time.Time  `db:"created_at"`
	UpdatedAt      time.Time  `db:"updated_at"`
	DeletedAt      *time.Time `db:"deleted_at"`
}

func (m stockBatchModel) toDomain() domain.StockBatch {
	return domain.StockBatch{
		ID:             m.ID,
		ItemID:         m.ItemID,
		WarehouseID:    m.WarehouseID,
		SourceInLineID: m.SourceInLineID,
		InitialQty:     m.InitialQty,
		RemainingQty:   m.RemainingQty,
		UnitCost:       m.UnitCost,
		ReceivedAt:     m.ReceivedAt,
		IsActive:       m.IsActive,
		CreatedAt:      m.CreatedAt,
		UpdatedAt:      m.UpdatedAt,
		DeletedAt:      m.DeletedAt,
	}
}

type stockBalanceModel struct {
	ID          uuid.UUID  `db:"id"`
	ItemID      uuid.UUID  `db:"item_id"`
	WarehouseID uuid.UUID  `db:"warehouse_id"`
	Qty         int        `db:"qty"`
	CreatedAt   time.Time  `db:"created_at"`
	UpdatedAt   time.Time  `db:"updated_at"`
	DeletedAt   *time.Time `db:"deleted_at"`
}

func (m stockBalanceModel) toDomain() domain.StockBalance {
	return domain.StockBalance{
		ID:          m.ID,
		ItemID:      m.ItemID,
		WarehouseID: m.WarehouseID,
		Qty:         m.Qty,
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
		DeletedAt:   m.DeletedAt,
	}
}

type stockMovementModel struct {
	ID            uuid.UUID  `db:"id"`
	ItemID        uuid.UUID  `db:"item_id"`
	WarehouseID   uuid.UUID  `db:"warehouse_id"`
	Type          string     `db:"type"`
	Quantity      int        `db:"quantity"`
	ReferenceType string     `db:"reference_type"`
	ReferenceID   uuid.UUID  `db:"reference_id"`
	StockBatchID  *uuid.UUID `db:"stock_batch_id"`
	CreatedAt     time.Time  `db:"created_at"`
}

func (m stockMovementModel) toDomain() domain.StockMovement {
	return domain.StockMovement{
		ID:            m.ID,
		ItemID:        m.ItemID,
		WarehouseID:   m.WarehouseID,
		Type:          domain.StockMovementType(m.Type),
		Quantity:      m.Quantity,
		ReferenceType: domain.StockReferenceType(m.ReferenceType),
		ReferenceID:   m.ReferenceID,
		StockBatchID:  m.StockBatchID,
		CreatedAt:     m.CreatedAt,
	}
}
