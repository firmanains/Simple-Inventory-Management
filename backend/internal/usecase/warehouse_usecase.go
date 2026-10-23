package usecase

import (
	"context"

	"inventory/backend/internal/domain"
)

type WarehouseUsecase struct {
	repo domain.WarehouseRepository
}

func NewWarehouseUsecase(repo domain.WarehouseRepository) *WarehouseUsecase {
	return &WarehouseUsecase{repo: repo}
}

func (u *WarehouseUsecase) Create(ctx context.Context, code, name string) (*domain.Warehouse, error) {
	w := &domain.Warehouse{Code: code, Name: name}
	if err := u.repo.Create(ctx, w); err != nil {
		return nil, err
	}
	return w, nil
}

func (u *WarehouseUsecase) List(ctx context.Context) ([]domain.Warehouse, error) {
	return u.repo.List(ctx)
}
