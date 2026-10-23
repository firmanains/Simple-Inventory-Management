package http

import (
	"sort"
	"time"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
	"inventory/backend/internal/usecase"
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

// allocationResponse is one FIFO allocation an Out line consumed, embedded
// in GET /api/inventory-outs/:id (PRD.md §7/§8 — "which batch, how much").
// batch_received_at is the field that lets a reviewer verify FIFO ordering
// directly from the JSON without cross-referencing another endpoint.
type allocationResponse struct {
	BatchID         uuid.UUID  `json:"batch_id"`
	BatchReceivedAt time.Time  `json:"batch_received_at"`
	BatchUnitCost   float64    `json:"batch_unit_cost"`
	Quantity        int        `json:"quantity"`
	ReleasedAt      *time.Time `json:"released_at,omitempty"`
}

func toAllocationResponse(a usecase.LineAllocation) allocationResponse {
	return allocationResponse{
		BatchID:         a.StockBatchID,
		BatchReceivedAt: a.ReceivedAt,
		BatchUnitCost:   a.UnitCost,
		Quantity:        a.Quantity,
		ReleasedAt:      a.ReleasedAt,
	}
}

type inventoryOutLineResponse struct {
	ID          uuid.UUID            `json:"id"`
	ItemID      uuid.UUID            `json:"item_id"`
	Quantity    int                  `json:"quantity"`
	Allocations []allocationResponse `json:"allocations"`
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
			ID:          l.ID,
			ItemID:      l.ItemID,
			Quantity:    l.Quantity,
			Allocations: []allocationResponse{},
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

// attachAllocations groups allocations by their Out line and assigns them to
// the matching line in resp, sorted oldest-batch-first so the JSON itself
// demonstrates FIFO ordering (PRD.md §7 decision, 2026-07-13). Draft lines
// keep the empty slice toInventoryOutResponse already set — this is only
// called for posted/cancelled documents.
func attachAllocations(resp *inventoryOutResponse, allocations []usecase.LineAllocation) {
	byLine := make(map[uuid.UUID][]usecase.LineAllocation, len(allocations))
	for _, a := range allocations {
		byLine[a.InventoryOutLineID] = append(byLine[a.InventoryOutLineID], a)
	}
	for i, line := range resp.Lines {
		lineAllocs := byLine[line.ID]
		sort.Slice(lineAllocs, func(i, j int) bool {
			return lineAllocs[i].ReceivedAt.Before(lineAllocs[j].ReceivedAt)
		})
		out := make([]allocationResponse, len(lineAllocs))
		for j, a := range lineAllocs {
			out[j] = toAllocationResponse(a)
		}
		resp.Lines[i].Allocations = out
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
