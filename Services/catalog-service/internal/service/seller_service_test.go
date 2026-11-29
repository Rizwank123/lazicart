package service

import (
	"context"
	"testing"
	"time"

	"github.com/Rizwank123/LahziCart/catalog-service/internal/models"
	"github.com/gofrs/uuid/v5"
	"github.com/jackc/pgx/v5"
)

type fakeSellerRepository struct {
	models.SellerRepository
	seller       models.Seller
	product      models.Product
	productErr   error
	createdOffer models.ProductOffer
	adminStatus  bool
}

func (r *fakeSellerRepository) GetSellerByUserID(context.Context, uuid.UUID) (models.Seller, error) {
	if r.seller.ID == uuid.Nil {
		return models.Seller{}, pgx.ErrNoRows
	}
	return r.seller, nil
}

func (r *fakeSellerRepository) GetSellerProduct(context.Context, uuid.UUID, uuid.UUID, bool) (models.Product, error) {
	if r.productErr != nil {
		return models.Product{}, r.productErr
	}
	return r.product, nil
}

func (r *fakeSellerRepository) SetSellerProductStatus(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ bool, admin bool) (models.Product, error) {
	r.adminStatus = admin
	return models.Product{Base: models.Base{ID: uuid.Must(uuid.NewV4())}}, nil
}

func (r *fakeSellerRepository) CreateProductOffer(_ context.Context, offer *models.ProductOffer) error {
	r.createdOffer = *offer
	return nil
}

type fakeSellerProductService struct {
	models.ProductService
	input models.CreateProductInput
}

func (s *fakeSellerProductService) SaveProduct(in models.CreateProductInput) (models.Product, error) {
	s.input = in
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	return models.Product{
		Base:     models.Base{ID: uuid.Must(uuid.NewV4())},
		Name:     in.Name,
		Price:    in.Price,
		Currency: in.Currency,
		SellerID: in.SellerID,
		IsActive: isActive,
	}, nil
}

func TestCreateProductPersistsInactiveState(t *testing.T) {
	repo := &fakeSellerRepository{seller: models.Seller{
		Base:     models.Base{ID: uuid.Must(uuid.NewV4())},
		UserID:   uuid.Must(uuid.NewV4()),
		IsActive: true,
	}}
	productService := &fakeSellerProductService{}
	service := NewSellerService(repo, productService)
	inactive := false

	product, err := service.CreateProduct(context.Background(), repo.seller.UserID, models.CreateSellerProductInput{
		Name:     "Draft product",
		Price:    500,
		Currency: "INR",
		IsActive: &inactive,
	})
	if err != nil {
		t.Fatalf("CreateProduct() error = %v", err)
	}
	if product.IsActive {
		t.Fatal("CreateProduct() returned an active product")
	}
	if productService.input.IsActive == nil || *productService.input.IsActive {
		t.Fatal("SaveProduct() did not receive the inactive state")
	}
	if productService.input.SellerID == nil || *productService.input.SellerID != repo.seller.ID {
		t.Fatal("SaveProduct() did not receive the seller owner")
	}
}

func TestCreateOfferRejectsProductOwnedByAnotherSeller(t *testing.T) {
	repo := &fakeSellerRepository{
		seller: models.Seller{
			Base:     models.Base{ID: uuid.Must(uuid.NewV4())},
			UserID:   uuid.Must(uuid.NewV4()),
			IsActive: true,
		},
		productErr: pgx.ErrNoRows,
	}
	service := NewSellerService(repo, &fakeSellerProductService{})

	_, err := service.CreateOffer(context.Background(), repo.seller.UserID, models.CreateProductOfferInput{
		ProductID:     uuid.Must(uuid.NewV4()),
		Title:         "Offer",
		DiscountType:  models.OfferDiscountPercentage,
		DiscountValue: 10,
		StartsAt:      time.Now().Add(-time.Hour),
		EndsAt:        time.Now().Add(time.Hour),
	}, false)
	if err != ErrProductNotFound {
		t.Fatalf("CreateOffer() error = %v, want %v", err, ErrProductNotFound)
	}
}

func TestAdminCanManageProductWithoutSellerProfile(t *testing.T) {
	repo := &fakeSellerRepository{}
	service := NewSellerService(repo, &fakeSellerProductService{})

	product, err := service.SetProductStatus(context.Background(), uuid.Must(uuid.NewV4()), uuid.Must(uuid.NewV4()), false, true)
	if err != nil {
		t.Fatalf("SetProductStatus() error = %v", err)
	}
	if product.ID == uuid.Nil {
		t.Fatal("SetProductStatus() returned an empty product")
	}
	if !repo.adminStatus {
		t.Fatal("SetProductStatus() did not apply the admin ownership bypass")
	}
}

func TestCreateOfferRejectsInvalidWindows(t *testing.T) {
	repo := &fakeSellerRepository{
		seller: models.Seller{
			Base:     models.Base{ID: uuid.Must(uuid.NewV4())},
			UserID:   uuid.Must(uuid.NewV4()),
			IsActive: true,
		},
		product: models.Product{Price: 100, Currency: "INR"},
	}
	service := NewSellerService(repo, &fakeSellerProductService{})
	now := time.Now()

	tests := []struct {
		name  string
		start time.Time
		end   time.Time
	}{
		{name: "missing start", end: now.Add(time.Hour)},
		{name: "missing end", start: now.Add(-time.Hour)},
		{name: "equal dates", start: now, end: now},
		{name: "reversed dates", start: now, end: now.Add(-time.Hour)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.CreateOffer(context.Background(), repo.seller.UserID, models.CreateProductOfferInput{
				ProductID:     uuid.Must(uuid.NewV4()),
				Title:         "Offer",
				DiscountType:  models.OfferDiscountPercentage,
				DiscountValue: 10,
				StartsAt:      test.start,
				EndsAt:        test.end,
			}, false)
			if err == nil {
				t.Fatal("CreateOffer() error = nil, want invalid offer window error")
			}
		})
	}
}

func TestAdminCanCreateOfferWithoutSellerProfile(t *testing.T) {
	sellerID := uuid.Must(uuid.NewV4())
	repo := &fakeSellerRepository{
		product: models.Product{
			Base:     models.Base{ID: uuid.Must(uuid.NewV4())},
			Price:    100,
			Currency: "INR",
			SellerID: &sellerID,
		},
	}
	service := NewSellerService(repo, &fakeSellerProductService{})

	offer, err := service.CreateOffer(context.Background(), uuid.Must(uuid.NewV4()), models.CreateProductOfferInput{
		ProductID:     repo.product.ID,
		Title:         "Admin offer",
		DiscountType:  models.OfferDiscountPercentage,
		DiscountValue: 10,
		StartsAt:      time.Now().Add(-time.Hour),
		EndsAt:        time.Now().Add(time.Hour),
	}, true)
	if err != nil {
		t.Fatalf("CreateOffer() error = %v", err)
	}
	if offer.SellerID != sellerID {
		t.Fatalf("offer seller id = %s, want %s", offer.SellerID, sellerID)
	}
	if repo.createdOffer.SellerID != sellerID {
		t.Fatalf("persisted offer seller id = %s, want %s", repo.createdOffer.SellerID, sellerID)
	}
}

func TestCreateOfferRejectsFixedDiscountAbovePrice(t *testing.T) {
	repo := &fakeSellerRepository{
		seller: models.Seller{
			Base:     models.Base{ID: uuid.Must(uuid.NewV4())},
			UserID:   uuid.Must(uuid.NewV4()),
			IsActive: true,
		},
		product: models.Product{Price: 100, Currency: "INR"},
	}
	service := NewSellerService(repo, &fakeSellerProductService{})

	_, err := service.CreateOffer(context.Background(), repo.seller.UserID, models.CreateProductOfferInput{
		ProductID:     uuid.Must(uuid.NewV4()),
		Title:         "Offer",
		DiscountType:  models.OfferDiscountFixed,
		DiscountValue: 101,
		StartsAt:      time.Now().Add(-time.Hour),
		EndsAt:        time.Now().Add(time.Hour),
	}, false)
	if err == nil {
		t.Fatal("CreateOffer() error = nil, want invalid discount error")
	}
}
