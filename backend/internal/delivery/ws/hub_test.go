package ws

import (
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"

	fasthttpws "github.com/fasthttp/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

type fakeItemRepo struct {
	item domain.Item
}

func (f *fakeItemRepo) Create(ctx context.Context, i *domain.Item) error { return nil }
func (f *fakeItemRepo) List(ctx context.Context) ([]domain.Item, error)  { return nil, nil }
func (f *fakeItemRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Item, error) {
	item := f.item
	return &item, nil
}

type fakeWarehouseRepo struct {
	warehouse domain.Warehouse
}

func (f *fakeWarehouseRepo) Create(ctx context.Context, w *domain.Warehouse) error { return nil }
func (f *fakeWarehouseRepo) List(ctx context.Context) ([]domain.Warehouse, error)  { return nil, nil }
func (f *fakeWarehouseRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Warehouse, error) {
	w := f.warehouse
	return &w, nil
}

// startTestServer boots a real Fiber app with the hub's WS route mounted at
// /api/stock/realtime on an ephemeral port, mirroring the production path
// wired in router.go.
func startTestServer(t *testing.T, hub *Hub) string {
	t.Helper()

	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	api := app.Group("/api")
	RegisterRoute(api, hub)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() { _ = app.Listener(ln) }()
	t.Cleanup(func() { _ = app.Shutdown() })

	return ln.Addr().String()
}

func dialClient(t *testing.T, addr string) *fasthttpws.Conn {
	t.Helper()
	conn, _, err := fasthttpws.DefaultDialer.Dial("ws://"+addr+"/api/stock/realtime", nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func (h *Hub) clientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

func waitForClientCount(t *testing.T, hub *Hub, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if hub.clientCount() == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d registered clients, got %d", want, hub.clientCount())
}

func TestHub_Broadcast_DeliversToConnectedClientsWithinTwoSeconds(t *testing.T) {
	item := domain.Item{ID: uuid.New(), SKU: "SKU-1", Name: "Widget"}
	warehouse := domain.Warehouse{ID: uuid.New(), Code: "WH-A", Name: "Main"}
	hub := NewHub(&fakeItemRepo{item: item}, &fakeWarehouseRepo{warehouse: warehouse})

	addr := startTestServer(t, hub)
	clientA := dialClient(t, addr)
	clientB := dialClient(t, addr)
	waitForClientCount(t, hub, 2)

	refID := uuid.New()
	occurredAt := time.Now()
	event := domain.StockUpdatedEvent{
		ItemID:          item.ID,
		WarehouseID:     warehouse.ID,
		Qty:             42,
		ChangeType:      domain.StockMovementTypeIn,
		ChangeQuantity:  10,
		ReferenceType:   domain.StockReferenceTypeInventoryIn,
		ReferenceID:     refID,
		ReferenceNumber: "IN-001",
		OccurredAt:      occurredAt,
	}

	start := time.Now()
	if err := hub.Broadcast(context.Background(), event); err != nil {
		t.Fatalf("Broadcast: %v", err)
	}

	for name, conn := range map[string]*fasthttpws.Conn{"A": clientA, "B": clientB} {
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("client %s: ReadMessage: %v", name, err)
		}
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Fatalf("client %s: took %v to receive event, expected < 2s (TC-09)", name, elapsed)
		}

		var payload wireEvent
		if err := json.Unmarshal(msg, &payload); err != nil {
			t.Fatalf("client %s: unmarshal: %v", name, err)
		}
		if payload.Event != "stock.updated" {
			t.Fatalf("client %s: expected event stock.updated, got %s", name, payload.Event)
		}
		if payload.ItemID != item.ID || payload.SKU != item.SKU {
			t.Fatalf("client %s: unexpected item fields: %+v", name, payload)
		}
		if payload.WarehouseID != warehouse.ID || payload.WarehouseCode != warehouse.Code {
			t.Fatalf("client %s: unexpected warehouse fields: %+v", name, payload)
		}
		if payload.Qty != 42 {
			t.Fatalf("client %s: expected qty 42, got %d", name, payload.Qty)
		}
		if payload.Change.Type != "IN" || payload.Change.Quantity != 10 {
			t.Fatalf("client %s: unexpected change: %+v", name, payload.Change)
		}
		if payload.Reference.Type != "inventory_in" || payload.Reference.ID != refID || payload.Reference.ReferenceNumber != "IN-001" {
			t.Fatalf("client %s: unexpected reference: %+v", name, payload.Reference)
		}
	}
}

func TestHub_Broadcast_LateConnectorDoesNotReceiveReplay(t *testing.T) {
	item := domain.Item{ID: uuid.New(), SKU: "SKU-1", Name: "Widget"}
	warehouse := domain.Warehouse{ID: uuid.New(), Code: "WH-A", Name: "Main"}
	hub := NewHub(&fakeItemRepo{item: item}, &fakeWarehouseRepo{warehouse: warehouse})

	addr := startTestServer(t, hub)
	early := dialClient(t, addr)
	waitForClientCount(t, hub, 1)

	event := domain.StockUpdatedEvent{
		ItemID:      item.ID,
		WarehouseID: warehouse.ID,
		Qty:         10,
		ChangeType:  domain.StockMovementTypeIn,
		OccurredAt:  time.Now(),
	}
	if err := hub.Broadcast(context.Background(), event); err != nil {
		t.Fatalf("Broadcast: %v", err)
	}

	// The already-connected client must still receive it.
	_ = early.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := early.ReadMessage(); err != nil {
		t.Fatalf("early client: expected to receive broadcast, got error: %v", err)
	}

	// A client connecting after the broadcast must NOT see it — no replay.
	late := dialClient(t, addr)
	waitForClientCount(t, hub, 2)

	_ = late.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if _, _, err := late.ReadMessage(); err == nil {
		t.Fatal("late client: expected no message (no replay), but received one")
	}
}
