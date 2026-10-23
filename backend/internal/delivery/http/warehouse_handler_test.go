package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"inventory/backend/internal/domain"
	"inventory/backend/internal/usecase"
)

type fakeWarehouseRepo struct {
	createErr error
}

func (f *fakeWarehouseRepo) Create(ctx context.Context, w *domain.Warehouse) error {
	if f.createErr != nil {
		return f.createErr
	}
	w.ID = uuid.New()
	return nil
}

func (f *fakeWarehouseRepo) List(ctx context.Context) ([]domain.Warehouse, error) {
	return []domain.Warehouse{{ID: uuid.New(), Code: "WH-1", Name: "Main"}}, nil
}

func (f *fakeWarehouseRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Warehouse, error) {
	return nil, domain.ErrNotFound
}

func newTestWarehouseApp(repo domain.WarehouseRepository) *fiber.App {
	app := fiber.New()
	h := NewWarehouseHandler(usecase.NewWarehouseUsecase(repo))
	app.Post("/api/warehouses", h.Create)
	app.Get("/api/warehouses", h.List)
	return app
}

func TestWarehouseHandler_Create(t *testing.T) {
	app := newTestWarehouseApp(&fakeWarehouseRepo{})

	body, _ := json.Marshal(map[string]string{"code": "WH-1", "name": "Main"})
	req := httptest.NewRequest("POST", "/api/warehouses", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}
}

func TestWarehouseHandler_Create_ValidationError(t *testing.T) {
	app := newTestWarehouseApp(&fakeWarehouseRepo{})

	body, _ := json.Marshal(map[string]string{"code": "", "name": ""})
	req := httptest.NewRequest("POST", "/api/warehouses", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}

	var payload errorResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if payload.Error.Code != "VALIDATION_ERROR" {
		t.Fatalf("expected VALIDATION_ERROR, got %s", payload.Error.Code)
	}
}

func TestWarehouseHandler_Create_DuplicateCode(t *testing.T) {
	app := newTestWarehouseApp(&fakeWarehouseRepo{createErr: domain.ErrDuplicateReference})

	body, _ := json.Marshal(map[string]string{"code": "WH-1", "name": "Main"})
	req := httptest.NewRequest("POST", "/api/warehouses", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusConflict {
		t.Fatalf("expected 409, got %d", resp.StatusCode)
	}
}

func TestWarehouseHandler_List(t *testing.T) {
	app := newTestWarehouseApp(&fakeWarehouseRepo{})

	req := httptest.NewRequest("GET", "/api/warehouses", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var got []warehouseResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 warehouse, got %d", len(got))
	}
}
