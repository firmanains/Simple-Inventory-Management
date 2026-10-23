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

type fakeItemRepo struct {
	createErr error
}

func (f *fakeItemRepo) Create(ctx context.Context, i *domain.Item) error {
	if f.createErr != nil {
		return f.createErr
	}
	i.ID = uuid.New()
	return nil
}

func (f *fakeItemRepo) List(ctx context.Context) ([]domain.Item, error) {
	return []domain.Item{{ID: uuid.New(), SKU: "SKU-1", Name: "Widget", Unit: "pcs"}}, nil
}

func (f *fakeItemRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Item, error) {
	return nil, domain.ErrNotFound
}

func newTestItemApp(repo domain.ItemRepository) *fiber.App {
	app := fiber.New()
	h := NewItemHandler(usecase.NewItemUsecase(repo))
	app.Post("/api/items", h.Create)
	app.Get("/api/items", h.List)
	return app
}

func TestItemHandler_Create(t *testing.T) {
	app := newTestItemApp(&fakeItemRepo{})

	body, _ := json.Marshal(map[string]string{"sku": "SKU-1", "name": "Widget", "unit": "pcs"})
	req := httptest.NewRequest("POST", "/api/items", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}
}

func TestItemHandler_Create_ValidationError(t *testing.T) {
	app := newTestItemApp(&fakeItemRepo{})

	body, _ := json.Marshal(map[string]string{"sku": "", "name": "", "unit": ""})
	req := httptest.NewRequest("POST", "/api/items", bytes.NewReader(body))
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

func TestItemHandler_Create_DuplicateSKU(t *testing.T) {
	app := newTestItemApp(&fakeItemRepo{createErr: domain.ErrDuplicateReference})

	body, _ := json.Marshal(map[string]string{"sku": "SKU-1", "name": "Widget", "unit": "pcs"})
	req := httptest.NewRequest("POST", "/api/items", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusConflict {
		t.Fatalf("expected 409, got %d", resp.StatusCode)
	}
}

func TestItemHandler_List(t *testing.T) {
	app := newTestItemApp(&fakeItemRepo{})

	req := httptest.NewRequest("GET", "/api/items", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var got []itemResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 item, got %d", len(got))
	}
}
