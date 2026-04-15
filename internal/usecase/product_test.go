package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/oolio/food-order/internal/domain"
)

// ─── GetAll ──────────────────────────────────────────────────────────────────

func TestGetAll_ReturnsProducts(t *testing.T) {
	repo := &fakeProductRepo{
		products: makeProducts(),
	}
	uc := NewProductUsecase(repo)

	products, err := uc.GetAll(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(products) != len(repo.products) {
		t.Errorf("got %d products, want %d", len(products), len(repo.products))
	}
}

func TestGetAll_EmptyList(t *testing.T) {
	uc := NewProductUsecase(&fakeProductRepo{products: map[string]domain.Product{}})

	products, err := uc.GetAll(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(products) != 0 {
		t.Errorf("got %d products, want 0", len(products))
	}
}

func TestGetAll_RepoError(t *testing.T) {
	repoErr := errors.New("db down")
	uc := NewProductUsecase(&fakeProductRepo{err: repoErr})

	_, err := uc.GetAll(context.Background())
	if err == nil {
		t.Fatal("expected error when repo fails")
	}
	if !errors.Is(err, repoErr) {
		t.Errorf("err = %v, want wrapping %v", err, repoErr)
	}
}

// ─── GetByID ─────────────────────────────────────────────────────────────────

func TestGetByID_Found(t *testing.T) {
	uc := NewProductUsecase(&fakeProductRepo{products: makeProducts()})

	p, err := uc.GetByID(context.Background(), "p01")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p == nil {
		t.Fatal("expected non-nil product")
	}
	if p.ID != "p01" {
		t.Errorf("ID = %q, want p01", p.ID)
	}
}

func TestGetByID_NotFound(t *testing.T) {
	uc := NewProductUsecase(&fakeProductRepo{products: makeProducts()})

	p, err := uc.GetByID(context.Background(), "nonexistent")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p != nil {
		t.Errorf("expected nil product for unknown id, got %+v", p)
	}
}

func TestGetByID_EmptyID(t *testing.T) {
	uc := NewProductUsecase(&fakeProductRepo{products: makeProducts()})

	_, err := uc.GetByID(context.Background(), "")
	if err == nil {
		t.Fatal("expected error for empty id")
	}
	var invalidInput domain.ErrInvalidInput
	if !errors.As(err, &invalidInput) {
		t.Errorf("err = %v, want ErrInvalidInput", err)
	}
}

func TestGetByID_RepoError(t *testing.T) {
	repoErr := errors.New("db down")
	uc := NewProductUsecase(&fakeProductRepo{err: repoErr})

	_, err := uc.GetByID(context.Background(), "p01")
	if err == nil {
		t.Fatal("expected error when repo fails")
	}
	if !errors.Is(err, repoErr) {
		t.Errorf("err = %v, want wrapping %v", err, repoErr)
	}
}
