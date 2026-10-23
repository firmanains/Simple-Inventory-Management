package ws

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

// Hub implements domain.Broadcaster over WebSocket. It fans out every
// stock.updated event to all currently-registered clients — broadcast is
// global, no per-room/per-warehouse subscription (PRD.md §6.6). A client
// that connects after an event was sent never sees it: there is no replay.
type Hub struct {
	itemRepo      domain.ItemRepository
	warehouseRepo domain.WarehouseRepository

	mu      sync.RWMutex
	clients map[*Client]struct{}
}

func NewHub(itemRepo domain.ItemRepository, warehouseRepo domain.WarehouseRepository) *Hub {
	return &Hub{
		itemRepo:      itemRepo,
		warehouseRepo: warehouseRepo,
		clients:       make(map[*Client]struct{}),
	}
}

func (h *Hub) register(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[c] = struct{}{}
}

func (h *Hub) unregister(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.clients[c]; ok {
		delete(h.clients, c)
		close(c.send)
	}
}

// Close closes every registered client's send channel, letting their
// writePump goroutines close the underlying connections and exit. Called
// during graceful shutdown (PRD.md §3: "Graceful shutdown ... menutup WS
// connections dan DB pool").
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		close(c.send)
		delete(h.clients, c)
	}
}

// wireEvent is the exact realtime payload shape from PRD.md §6.6.
type wireEvent struct {
	Event         string        `json:"event"`
	ItemID        uuid.UUID     `json:"item_id"`
	SKU           string        `json:"sku"`
	WarehouseID   uuid.UUID     `json:"warehouse_id"`
	WarehouseCode string        `json:"warehouse_code"`
	Qty           int           `json:"qty"`
	Change        wireChange    `json:"change"`
	Reference     wireReference `json:"reference"`
	Timestamp     time.Time     `json:"timestamp"`
}

type wireChange struct {
	Type     string `json:"type"`
	Quantity int    `json:"quantity"`
}

type wireReference struct {
	Type            string    `json:"type"`
	ID              uuid.UUID `json:"id"`
	ReferenceNumber string    `json:"reference_number"`
}

// Broadcast resolves the SKU/warehouse code the domain event doesn't carry
// (the usecases that build it only hold IDs), marshals the PRD.md §6.6 wire
// shape, and fans it out to every connected client. Must only be called
// after the originating transaction has committed (PRD.md §3 decision #7).
func (h *Hub) Broadcast(ctx context.Context, event domain.StockUpdatedEvent) error {
	item, err := h.itemRepo.GetByID(ctx, event.ItemID)
	if err != nil {
		return err
	}
	warehouse, err := h.warehouseRepo.GetByID(ctx, event.WarehouseID)
	if err != nil {
		return err
	}

	payload := wireEvent{
		Event:         "stock.updated",
		ItemID:        event.ItemID,
		SKU:           item.SKU,
		WarehouseID:   event.WarehouseID,
		WarehouseCode: warehouse.Code,
		Qty:           event.Qty,
		Change: wireChange{
			Type:     string(event.ChangeType),
			Quantity: event.ChangeQuantity,
		},
		Reference: wireReference{
			Type:            string(event.ReferenceType),
			ID:              event.ReferenceID,
			ReferenceNumber: event.ReferenceNumber,
		},
		Timestamp: event.OccurredAt,
	}

	msg, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		select {
		case c.send <- msg:
		default:
			slog.WarnContext(ctx, "dropping stock update for slow client")
		}
	}
	return nil
}
