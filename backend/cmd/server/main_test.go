package main

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

// TestNewCORSMiddleware_AllowsConfiguredOrigin catches the gap where
// CORS_ORIGIN was loaded into config but never actually wired onto the
// Fiber app: every browser-triggered mutation (not SSR, which goes
// container-to-container and never hits CORS) failed the preflight with no
// Access-Control-Allow-Origin header at all.
func TestNewCORSMiddleware_AllowsConfiguredOrigin(t *testing.T) {
	app := fiber.New()
	app.Use(newCORSMiddleware("http://localhost:3000"))
	app.Post("/api/inventory-ins", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusCreated) })

	preflight := httptest.NewRequest("OPTIONS", "/api/inventory-ins", nil)
	preflight.Header.Set("Origin", "http://localhost:3000")
	preflight.Header.Set("Access-Control-Request-Method", "POST")
	preflight.Header.Set("Access-Control-Request-Headers", "Content-Type")

	resp, err := app.Test(preflight)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusNoContent {
		t.Fatalf("expected 204 for preflight, got %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "http://localhost:3000" {
		t.Fatalf("expected Access-Control-Allow-Origin: http://localhost:3000, got %q", got)
	}
	if got := resp.Header.Get("Access-Control-Allow-Methods"); got == "" {
		t.Fatalf("expected Access-Control-Allow-Methods to be set")
	}
}

func TestNewCORSMiddleware_RejectsUnconfiguredOrigin(t *testing.T) {
	app := fiber.New()
	app.Use(newCORSMiddleware("http://localhost:3000"))
	app.Get("/healthz", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	req := httptest.NewRequest("GET", "/healthz", nil)
	req.Header.Set("Origin", "http://evil.example")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("expected no Access-Control-Allow-Origin for an unconfigured origin, got %q", got)
	}
}
