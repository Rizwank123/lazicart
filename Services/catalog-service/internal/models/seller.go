package models

import (
	"context"
	"time"

	"github.com/gofrs/uuid/v5"
)

const (
	OfferDiscountPercentage = "percentage"
	OfferDiscountFixed      = "fixed"
)

type Seller struct {
	Base
	UserID       uuid.UUID `json:"user_id" db:"user_id"`
	BusinessName string    `json:"business_name" db:"business_name"`
	Description  *string   `json:"description,omitempty" db:"description"`
	IsActive     bool      `json:"is_active" db:"is_active"`
	BaseAudit
}

type ProductOffer struct {
	Base
	ProductID     uuid.UUID `json:"product_id" db:"product_id"`
	SellerID      uuid.UUID `json:"seller_id" db:"seller_id"`
	Title         string    `json:"title" db:"title"`
	DiscountType  string    `json:"discount_type" db:"discount_type"`
	DiscountValue float64   `json:"discount_value" db:"discount_value"`
	StartsAt      time.Time `json:"starts_at" db:"starts_at"`
	EndsAt        time.Time `json:"ends_at" db:"ends_at"`
	IsActive      bool      `json:"is_active" db:"is_active"`
	BaseAudit
}

type CreateSellerProfileInput struct {
	BusinessName string  `json:"business_name"`
	Description  *string `json:"description,omitempty"`
}

type CreateSellerProductInput struct {
	Name        string                 `json:"name"`
	Description *string                `json:"description,omitempty"`
	Price       float64                `json:"price"`
	Currency    string                 `json:"currency"`
	CategoryID  *uuid.UUID             `json:"category_id,omitempty"`
	Brand       *string                `json:"brand,omitempty"`
	Attributes  map[string]interface{} `json:"attributes,omitempty"`
	IsActive    *bool                  `json:"is_active,omitempty"`
}

type CreateProductOfferInput struct {
	ProductID     uuid.UUID `json:"product_id"`
	Title         string    `json:"title"`
	DiscountType  string    `json:"discount_type"`
	DiscountValue float64   `json:"discount_value"`
	StartsAt      time.Time `json:"starts_at"`
	EndsAt        time.Time `json:"ends_at"`
	IsActive      *bool     `json:"is_active,omitempty"`
}

type UpdateStatusInput struct {
	IsActive *bool `json:"is_active"`
}

type SellerRepository interface {
	GetSellerByUserID(ctx context.Context, userID uuid.UUID) (Seller, error)
	UpsertSeller(ctx context.Context, seller *Seller) error
	ListSellerProducts(ctx context.Context, sellerID uuid.UUID, limit, offset int64, admin bool) ([]Product, int64, error)
	GetSellerProduct(ctx context.Context, productID, sellerID uuid.UUID, admin bool) (Product, error)
	SetSellerProductStatus(ctx context.Context, productID, sellerID uuid.UUID, isActive bool, admin bool) (Product, error)
	CreateProductOffer(ctx context.Context, offer *ProductOffer) error
	ListSellerOffers(ctx context.Context, sellerID uuid.UUID, limit, offset int64, admin bool) ([]ProductOffer, int64, error)
	SetProductOfferStatus(ctx context.Context, offerID, sellerID uuid.UUID, isActive bool, admin bool) (ProductOffer, error)
	DeleteProductOffer(ctx context.Context, offerID, sellerID uuid.UUID, admin bool) error
}

type SellerService interface {
	GetProfile(ctx context.Context, userID uuid.UUID) (Seller, error)
	CreateProfile(ctx context.Context, userID uuid.UUID, in CreateSellerProfileInput) (Seller, error)
	ListProducts(ctx context.Context, userID uuid.UUID, limit, page int, admin bool) ([]Product, int64, error)
	CreateProduct(ctx context.Context, userID uuid.UUID, in CreateSellerProductInput) (Product, error)
	SetProductStatus(ctx context.Context, userID, productID uuid.UUID, isActive bool, admin bool) (Product, error)
	ListOffers(ctx context.Context, userID uuid.UUID, limit, page int, admin bool) ([]ProductOffer, int64, error)
	CreateOffer(ctx context.Context, userID uuid.UUID, in CreateProductOfferInput, admin bool) (ProductOffer, error)
	SetOfferStatus(ctx context.Context, userID, offerID uuid.UUID, isActive bool, admin bool) (ProductOffer, error)
	DeleteOffer(ctx context.Context, userID, offerID uuid.UUID, admin bool) error
}
