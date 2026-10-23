package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"

	httpdelivery "inventory/backend/internal/delivery/http"
	"inventory/backend/internal/infrastructure/config"
	"inventory/backend/internal/infrastructure/database"
	"inventory/backend/internal/seed"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg := config.Load()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	conn, err := database.Connect(ctx, cfg.DatabaseDSN)
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := conn.Close(); err != nil {
			slog.Error("failed to close db connection", "error", err)
		}
	}()

	if err := database.Migrate(conn.DB); err != nil {
		slog.Error("failed to run migrations", "error", err)
		os.Exit(1)
	}
	slog.Info("migrations applied")

	if err := seed.Run(ctx, conn, cfg.Seed); err != nil {
		slog.Error("failed to seed data", "error", err)
		os.Exit(1)
	}

	app := fiber.New()

	// Browser fetches (not SSR — those go container-to-container) hit this
	// from a different origin, so every mutating verb needs an explicit
	// preflight response (PRD.md §8 dual base URL gotcha #2).
	app.Use(newCORSMiddleware(cfg.CORSOrigin))

	app.Get("/healthz", func(c *fiber.Ctx) error {
		return c.SendStatus(fiber.StatusOK)
	})

	hub := httpdelivery.RegisterRoutes(app, conn)

	go func() {
		if err := app.Listen(":" + cfg.Port); err != nil {
			slog.Error("server stopped", "error", err)
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down")

	hub.Close()

	if err := app.ShutdownWithContext(context.Background()); err != nil {
		slog.Error("error during shutdown", "error", err)
	}
}

func newCORSMiddleware(origin string) fiber.Handler {
	return cors.New(cors.Config{
		AllowOrigins: origin,
		AllowMethods: "GET,POST,PUT,DELETE,OPTIONS",
		AllowHeaders: "Content-Type",
	})
}
