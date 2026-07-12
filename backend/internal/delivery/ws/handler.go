package ws

import (
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/websocket/v2"
)

// RegisterRoute mounts GET /stock/realtime on router (the caller passes in
// the /api group, so the final path is /api/stock/realtime per PRD.md §7).
// A plain middleware gate is required first — Fiber's websocket middleware
// only upgrades requests that already carry the Upgrade header, anything
// else falls through to it as a normal HTTP request.
func RegisterRoute(router fiber.Router, hub *Hub) {
	router.Use("/stock/realtime", func(c *fiber.Ctx) error {
		if websocket.IsWebSocketUpgrade(c) {
			return c.Next()
		}
		return fiber.ErrUpgradeRequired
	})

	router.Get("/stock/realtime", websocket.New(func(conn *websocket.Conn) {
		client := newClient(hub, conn)
		hub.register(client)

		go client.writePump()
		client.readPump()
	}))
}
