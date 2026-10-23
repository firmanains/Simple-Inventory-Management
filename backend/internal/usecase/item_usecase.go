package usecase

import (
	"context"

	"inventory/backend/internal/domain"
)

type ItemUsecase struct {
	repo domain.ItemRepository
}

func NewItemUsecase(repo domain.ItemRepository) *ItemUsecase {
	return &ItemUsecase{repo: repo}
}

func (u *ItemUsecase) Create(ctx context.Context, sku, name, unit string) (*domain.Item, error) {
	i := &domain.Item{SKU: sku, Name: name, Unit: unit}
	if err := u.repo.Create(ctx, i); err != nil {
		return nil, err
	}
	return i, nil
}

func (u *ItemUsecase) List(ctx context.Context) ([]domain.Item, error) {
	return u.repo.List(ctx)
}
