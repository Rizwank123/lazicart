package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Rizwank123/LahziCart/catalog-service/internal/models"
	"github.com/gofrs/uuid/v5"
	"github.com/jackc/pgx/v5"
)

var (
	ErrSellerProfileRequired = errors.New("seller profile is required")
	ErrSellerNotFound        = errors.New("seller profile not found")
	ErrProductNotFound       = errors.New("product not found")
	ErrOfferNotFound         = errors.New("offer not found")
	ErrSellerInactive        = errors.New("seller profile is inactive")
	ErrInvalidSellerInput    = errors.New("invalid seller input")
)

type SellerServiceImpl struct {
	repo           models.SellerRepository
	productService models.ProductService
}

func NewSellerService(repo models.SellerRepository, productService models.ProductService) models.SellerService {
	return &SellerServiceImpl{repo: repo, productService: productService}
}

func (s *SellerServiceImpl) GetProfile(ctx context.Context, userID uuid.UUID) (models.Seller, error) {
	seller, err := s.repo.GetSellerByUserID(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Seller{}, ErrSellerNotFound
	}
	return seller, err
}

func (s *SellerServiceImpl) CreateProfile(ctx context.Context, userID uuid.UUID, in models.CreateSellerProfileInput) (models.Seller, error) {
	businessName := strings.TrimSpace(in.BusinessName)
	if businessName == "" {
		return models.Seller{}, fmt.Errorf("%w: business name is required", ErrInvalidSellerInput)
	}
	if len(businessName) > 255 {
		return models.Seller{}, fmt.Errorf("%w: business name must not exceed 255 characters", ErrInvalidSellerInput)
	}
	seller := models.Seller{
		UserID:       userID,
		BusinessName: businessName,
		Description:  in.Description,
		IsActive:     true,
	}
	if err := s.repo.UpsertSeller(ctx, &seller); err != nil {
		return models.Seller{}, err
	}
	return seller, nil
}

func (s *SellerServiceImpl) ListProducts(ctx context.Context, userID uuid.UUID, limit, page int, admin bool) ([]models.Product, int64, error) {
	if limit <= 0 {
		limit = 20
	}
	if page <= 0 {
		page = 1
	}
	if admin {
		return s.repo.ListSellerProducts(ctx, uuid.Nil, int64(limit), sellerOffset(page, limit), true)
	}
	seller, err := s.requireSeller(ctx, userID)
	if err != nil {
		return nil, 0, err
	}
	return s.repo.ListSellerProducts(ctx, seller.ID, int64(limit), sellerOffset(page, limit), false)
}

func (s *SellerServiceImpl) CreateProduct(ctx context.Context, userID uuid.UUID, in models.CreateSellerProductInput) (models.Product, error) {
	if strings.TrimSpace(in.Name) == "" {
		return models.Product{}, fmt.Errorf("%w: name is required", ErrInvalidSellerInput)
	}
	if in.Price <= 0 {
		return models.Product{}, fmt.Errorf("%w: price must be greater than zero", ErrInvalidSellerInput)
	}
	currencyCode, err := normalizeCurrency(in.Currency)
	if err != nil {
		return models.Product{}, fmt.Errorf("%w: %v", ErrInvalidSellerInput, err)
	}
	seller, err := s.requireSeller(ctx, userID)
	if err != nil {
		return models.Product{}, err
	}
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	product, err := s.productService.SaveProduct(models.CreateProductInput{
		Name:        in.Name,
		Description: in.Description,
		Price:       in.Price,
		Currency:    currencyCode,
		CategoryID:  in.CategoryID,
		Brand:       in.Brand,
		Attributes:  in.Attributes,
		IsActive:    &isActive,
		SellerID:    &seller.ID,
	})
	if err != nil {
		return models.Product{}, err
	}
	return product, nil
}

func (s *SellerServiceImpl) SetProductStatus(ctx context.Context, userID, productID uuid.UUID, isActive bool, admin bool) (models.Product, error) {
	sellerID := uuid.Nil
	if !admin {
		seller, err := s.requireSeller(ctx, userID)
		if err != nil {
			return models.Product{}, err
		}
		sellerID = seller.ID
	}
	product, err := s.repo.SetSellerProductStatus(ctx, productID, sellerID, isActive, admin)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Product{}, ErrProductNotFound
	}
	return product, err
}

func (s *SellerServiceImpl) ListOffers(ctx context.Context, userID uuid.UUID, limit, page int, admin bool) ([]models.ProductOffer, int64, error) {
	if limit <= 0 {
		limit = 20
	}
	if page <= 0 {
		page = 1
	}
	if admin {
		return s.repo.ListSellerOffers(ctx, uuid.Nil, int64(limit), sellerOffset(page, limit), true)
	}
	seller, err := s.requireSeller(ctx, userID)
	if err != nil {
		return nil, 0, err
	}
	return s.repo.ListSellerOffers(ctx, seller.ID, int64(limit), sellerOffset(page, limit), false)
}

func (s *SellerServiceImpl) CreateOffer(ctx context.Context, userID uuid.UUID, in models.CreateProductOfferInput, admin bool) (models.ProductOffer, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return models.ProductOffer{}, fmt.Errorf("%w: offer title is required", ErrInvalidSellerInput)
	}
	if len(title) > 255 {
		return models.ProductOffer{}, fmt.Errorf("%w: offer title must not exceed 255 characters", ErrInvalidSellerInput)
	}
	discountType := strings.ToLower(strings.TrimSpace(in.DiscountType))
	if discountType != models.OfferDiscountPercentage && discountType != models.OfferDiscountFixed {
		return models.ProductOffer{}, fmt.Errorf("%w: discount type must be percentage or fixed", ErrInvalidSellerInput)
	}
	if in.DiscountValue <= 0 {
		return models.ProductOffer{}, fmt.Errorf("%w: discount value must be greater than zero", ErrInvalidSellerInput)
	}
	if discountType == models.OfferDiscountPercentage && in.DiscountValue > 100 {
		return models.ProductOffer{}, fmt.Errorf("%w: percentage discount must not exceed 100", ErrInvalidSellerInput)
	}
	if in.StartsAt.IsZero() || in.EndsAt.IsZero() {
		return models.ProductOffer{}, fmt.Errorf("%w: offer start and end dates are required", ErrInvalidSellerInput)
	}
	if !in.EndsAt.After(in.StartsAt) {
		return models.ProductOffer{}, fmt.Errorf("%w: offer end date must be after its start date", ErrInvalidSellerInput)
	}

	sellerID := uuid.Nil
	if admin {
		product, err := s.repo.GetSellerProduct(ctx, in.ProductID, uuid.Nil, true)
		if errors.Is(err, pgx.ErrNoRows) {
			return models.ProductOffer{}, ErrProductNotFound
		}
		if err != nil {
			return models.ProductOffer{}, err
		}
		if product.SellerID == nil {
			return models.ProductOffer{}, ErrProductNotFound
		}
		sellerID = *product.SellerID
	} else {
		seller, err := s.requireSeller(ctx, userID)
		if err != nil {
			return models.ProductOffer{}, err
		}
		sellerID = seller.ID
	}

	product, err := s.repo.GetSellerProduct(ctx, in.ProductID, sellerID, admin)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.ProductOffer{}, ErrProductNotFound
	}
	if err != nil {
		return models.ProductOffer{}, err
	}
	if discountType == models.OfferDiscountFixed && in.DiscountValue > product.Price {
		return models.ProductOffer{}, fmt.Errorf("%w: fixed discount must not exceed the product price", ErrInvalidSellerInput)
	}

	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	offer := models.ProductOffer{
		ProductID:     in.ProductID,
		SellerID:      sellerID,
		Title:         title,
		DiscountType:  discountType,
		DiscountValue: in.DiscountValue,
		StartsAt:      in.StartsAt.UTC(),
		EndsAt:        in.EndsAt.UTC(),
		IsActive:      isActive,
	}
	if err := s.repo.CreateProductOffer(ctx, &offer); err != nil {
		return models.ProductOffer{}, fmt.Errorf("create product offer: %w", err)
	}
	return offer, nil
}

func (s *SellerServiceImpl) SetOfferStatus(ctx context.Context, userID, offerID uuid.UUID, isActive bool, admin bool) (models.ProductOffer, error) {
	sellerID := uuid.Nil
	if !admin {
		seller, err := s.requireSeller(ctx, userID)
		if err != nil {
			return models.ProductOffer{}, err
		}
		sellerID = seller.ID
	}
	offer, err := s.repo.SetProductOfferStatus(ctx, offerID, sellerID, isActive, admin)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.ProductOffer{}, ErrOfferNotFound
	}
	return offer, err
}

func (s *SellerServiceImpl) DeleteOffer(ctx context.Context, userID, offerID uuid.UUID, admin bool) error {
	sellerID := uuid.Nil
	if !admin {
		seller, err := s.requireSeller(ctx, userID)
		if err != nil {
			return err
		}
		sellerID = seller.ID
	}
	if err := s.repo.DeleteProductOffer(ctx, offerID, sellerID, admin); errors.Is(err, pgx.ErrNoRows) {
		return ErrOfferNotFound
	} else {
		return err
	}
}

func sellerOffset(page, limit int) int64 {
	if page <= 1 {
		return 0
	}
	if page > 100_000 {
		page = 100_000
	}
	return int64(page-1) * int64(limit)
}

func (s *SellerServiceImpl) requireSeller(ctx context.Context, userID uuid.UUID) (models.Seller, error) {
	seller, err := s.repo.GetSellerByUserID(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Seller{}, ErrSellerProfileRequired
	}
	if err != nil {
		return models.Seller{}, err
	}
	if !seller.IsActive {
		return models.Seller{}, ErrSellerInactive
	}
	return seller, nil
}
