package http

import (
	"time"

	"github.com/google/uuid"

	"yubiteck/backend/internal/domain"
)

type createWarehouseRequest struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type warehouseResponse struct {
	ID        uuid.UUID `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toWarehouseResponse(w domain.Warehouse) warehouseResponse {
	return warehouseResponse{
		ID:        w.ID,
		Code:      w.Code,
		Name:      w.Name,
		CreatedAt: w.CreatedAt,
		UpdatedAt: w.UpdatedAt,
	}
}

type createItemRequest struct {
	SKU  string `json:"sku"`
	Name string `json:"name"`
	Unit string `json:"unit"`
}

type itemResponse struct {
	ID        uuid.UUID `json:"id"`
	SKU       string    `json:"sku"`
	Name      string    `json:"name"`
	Unit      string    `json:"unit"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toItemResponse(i domain.Item) itemResponse {
	return itemResponse{
		ID:        i.ID,
		SKU:       i.SKU,
		Name:      i.Name,
		Unit:      i.Unit,
		CreatedAt: i.CreatedAt,
		UpdatedAt: i.UpdatedAt,
	}
}

type inventoryInLineRequest struct {
	ItemID   uuid.UUID `json:"item_id"`
	Quantity int       `json:"quantity"`
	UnitCost float64   `json:"unit_cost"`
}

// inventoryInRequest is the body shape for both create and update — PUT
// replaces the whole document in one shot (PRD.md §7).
type inventoryInRequest struct {
	ReferenceNumber string                    `json:"reference_number"`
	WarehouseID     uuid.UUID                 `json:"warehouse_id"`
	DocDate         string                    `json:"doc_date"`
	Note            *string                   `json:"note"`
	Lines           []inventoryInLineRequest  `json:"lines"`
}

type inventoryInLineResponse struct {
	ID       uuid.UUID `json:"id"`
	ItemID   uuid.UUID `json:"item_id"`
	Quantity int       `json:"quantity"`
	UnitCost float64   `json:"unit_cost"`
}

type inventoryInResponse struct {
	ID              uuid.UUID                 `json:"id"`
	ReferenceNumber string                    `json:"reference_number"`
	WarehouseID     uuid.UUID                 `json:"warehouse_id"`
	DocDate         string                    `json:"doc_date"`
	Status          string                    `json:"status"`
	Note            *string                   `json:"note"`
	PostedAt        *time.Time                `json:"posted_at,omitempty"`
	CancelledAt     *time.Time                `json:"cancelled_at,omitempty"`
	CreatedAt       time.Time                 `json:"created_at"`
	UpdatedAt       time.Time                 `json:"updated_at"`
	Lines           []inventoryInLineResponse `json:"lines,omitempty"`
}

func toInventoryInResponse(in domain.InventoryIn) inventoryInResponse {
	lines := make([]inventoryInLineResponse, len(in.Lines))
	for i, l := range in.Lines {
		lines[i] = inventoryInLineResponse{
			ID:       l.ID,
			ItemID:   l.ItemID,
			Quantity: l.Quantity,
			UnitCost: l.UnitCost,
		}
	}
	return inventoryInResponse{
		ID:              in.ID,
		ReferenceNumber: in.ReferenceNumber,
		WarehouseID:     in.WarehouseID,
		DocDate:         in.DocDate.Format(dateLayout),
		Status:          string(in.Status),
		Note:            in.Note,
		PostedAt:        in.PostedAt,
		CancelledAt:     in.CancelledAt,
		CreatedAt:       in.CreatedAt,
		UpdatedAt:       in.UpdatedAt,
		Lines:           lines,
	}
}

// inventoryInListResponse is the PRD.md §7 pagination shape (TC-03).
type inventoryInListResponse struct {
	Data     []inventoryInResponse `json:"data"`
	Total    int                   `json:"total"`
	Page     int                   `json:"page"`
	PerPage  int                   `json:"per_page"`
	LastPage int                   `json:"last_page"`
}
