package http

import (
	"time"

	"github.com/google/uuid"

	"yubiteck/backend/internal/domain"
	"yubiteck/backend/internal/usecase"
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
	ReferenceNumber string                   `json:"reference_number"`
	WarehouseID     uuid.UUID                `json:"warehouse_id"`
	DocDate         string                   `json:"doc_date"`
	Note            *string                  `json:"note"`
	Lines           []inventoryInLineRequest `json:"lines"`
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

type inventoryOutLineRequest struct {
	ItemID   uuid.UUID `json:"item_id"`
	Quantity int       `json:"quantity"`
}

// inventoryOutRequest is the body shape for both create and update — PUT
// replaces the whole document in one shot (PRD.md §7).
type inventoryOutRequest struct {
	ReferenceNumber string                    `json:"reference_number"`
	WarehouseID     uuid.UUID                 `json:"warehouse_id"`
	DocDate         string                    `json:"doc_date"`
	Note            *string                   `json:"note"`
	Lines           []inventoryOutLineRequest `json:"lines"`
}

type inventoryOutLineResponse struct {
	ID       uuid.UUID `json:"id"`
	ItemID   uuid.UUID `json:"item_id"`
	Quantity int       `json:"quantity"`
}

type inventoryOutResponse struct {
	ID              uuid.UUID                  `json:"id"`
	ReferenceNumber string                     `json:"reference_number"`
	WarehouseID     uuid.UUID                  `json:"warehouse_id"`
	DocDate         string                     `json:"doc_date"`
	Status          string                     `json:"status"`
	Note            *string                    `json:"note"`
	PostedAt        *time.Time                 `json:"posted_at,omitempty"`
	CancelledAt     *time.Time                 `json:"cancelled_at,omitempty"`
	CreatedAt       time.Time                  `json:"created_at"`
	UpdatedAt       time.Time                  `json:"updated_at"`
	Lines           []inventoryOutLineResponse `json:"lines,omitempty"`
}

func toInventoryOutResponse(out domain.InventoryOut) inventoryOutResponse {
	lines := make([]inventoryOutLineResponse, len(out.Lines))
	for i, l := range out.Lines {
		lines[i] = inventoryOutLineResponse{
			ID:       l.ID,
			ItemID:   l.ItemID,
			Quantity: l.Quantity,
		}
	}
	return inventoryOutResponse{
		ID:              out.ID,
		ReferenceNumber: out.ReferenceNumber,
		WarehouseID:     out.WarehouseID,
		DocDate:         out.DocDate.Format(dateLayout),
		Status:          string(out.Status),
		Note:            out.Note,
		PostedAt:        out.PostedAt,
		CancelledAt:     out.CancelledAt,
		CreatedAt:       out.CreatedAt,
		UpdatedAt:       out.UpdatedAt,
		Lines:           lines,
	}
}

// inventoryOutListResponse is the PRD.md §7 pagination shape (TC-03).
type inventoryOutListResponse struct {
	Data     []inventoryOutResponse `json:"data"`
	Total    int                    `json:"total"`
	Page     int                    `json:"page"`
	PerPage  int                    `json:"per_page"`
	LastPage int                    `json:"last_page"`
}

// itemStockBalanceResponse is one row of the `balances` breakdown in
// itemStockResponse (PRD.md §7).
type itemStockBalanceResponse struct {
	Warehouse warehouseResponse `json:"warehouse"`
	Qty       int               `json:"qty"`
}

// itemStockResponse is the response for GET /api/items/:item_id/stock.
type itemStockResponse struct {
	Item     itemResponse               `json:"item"`
	TotalQty int                        `json:"total_qty"`
	Balances []itemStockBalanceResponse `json:"balances"`
}

func toItemStockResponse(s usecase.ItemStock) itemStockResponse {
	balances := make([]itemStockBalanceResponse, len(s.Balances))
	for i, b := range s.Balances {
		balances[i] = itemStockBalanceResponse{Warehouse: toWarehouseResponse(b.Warehouse), Qty: b.Qty}
	}
	return itemStockResponse{
		Item:     toItemResponse(s.Item),
		TotalQty: s.TotalQty,
		Balances: balances,
	}
}

// warehouseStockRowResponse is one row of GET /api/warehouses/:warehouse_id/stock.
type warehouseStockRowResponse struct {
	Item itemResponse `json:"item"`
	Qty  int          `json:"qty"`
}

func toWarehouseStockRowResponse(r usecase.WarehouseStockRow) warehouseStockRowResponse {
	return warehouseStockRowResponse{Item: toItemResponse(r.Item), Qty: r.Qty}
}

// warehouseStockListResponse is the PRD.md §7 pagination shape for
// GET /api/warehouses/:warehouse_id/stock.
type warehouseStockListResponse struct {
	Data     []warehouseStockRowResponse `json:"data"`
	Total    int                         `json:"total"`
	Page     int                         `json:"page"`
	PerPage  int                         `json:"per_page"`
	LastPage int                         `json:"last_page"`
}

// stockMovementResponse is one row of GET /api/items/:item_id/stock/movements.
type stockMovementResponse struct {
	ID            uuid.UUID  `json:"id"`
	Type          string     `json:"type"`
	Quantity      int        `json:"quantity"`
	ReferenceType string     `json:"reference_type"`
	ReferenceID   uuid.UUID  `json:"reference_id"`
	StockBatchID  *uuid.UUID `json:"stock_batch_id"`
	CreatedAt     time.Time  `json:"created_at"`
}

func toStockMovementResponse(m domain.StockMovement) stockMovementResponse {
	return stockMovementResponse{
		ID:            m.ID,
		Type:          string(m.Type),
		Quantity:      m.Quantity,
		ReferenceType: string(m.ReferenceType),
		ReferenceID:   m.ReferenceID,
		StockBatchID:  m.StockBatchID,
		CreatedAt:     m.CreatedAt,
	}
}

// stockMovementListResponse is the PRD.md §7 pagination shape for
// GET /api/items/:item_id/stock/movements.
type stockMovementListResponse struct {
	Data     []stockMovementResponse `json:"data"`
	Total    int                     `json:"total"`
	Page     int                     `json:"page"`
	PerPage  int                     `json:"per_page"`
	LastPage int                     `json:"last_page"`
}
