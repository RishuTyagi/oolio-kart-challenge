package usecase

import (
	"context"
	"fmt"

	"github.com/oolio/food-order/internal/domain"
)

type ProductUsecase struct {
	repo domain.ProductRepository
}

func NewProductUsecase(repo domain.ProductRepository) *ProductUsecase {
	return &ProductUsecase{repo: repo}
}

func (u *ProductUsecase) GetAll(ctx context.Context) ([]domain.Product, error) {
	products, err := u.repo.GetAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("get all products: %w", err)
	}
	return products, nil
}

func (u *ProductUsecase) GetByID(ctx context.Context, id string) (*domain.Product, error) {
	if id == "" {
		return nil, domain.ErrInvalidInput("product id is required")
	}

	product, err := u.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get product by id: %w", err)
	}
	return product, nil
}
