package repository

import (
	"testing"
	"time"

	"github.com/Rizwank123/LahziCart/catalog-service/internal/models"
	"github.com/gofrs/uuid/v5"
)

func TestApplyCurrentProductOffersUsesLatestStartedWindow(t *testing.T) {
	productID := uuid.Must(uuid.NewV4())
	products := []models.Product{{
		Base:  models.Base{ID: productID},
		Price: 1000,
	}}
	index := map[uuid.UUID]int{productID: 0}
	now := time.Now()

	// attachCurrentProductOffers sorts enabled windows by starts_at in
	// descending order. The first matching offer for a product is effective.
	offers := []models.ProductOffer{
		{
			Base:          models.Base{ID: uuid.Must(uuid.NewV4())},
			ProductID:     productID,
			Title:         "Current",
			DiscountType:  models.OfferDiscountPercentage,
			DiscountValue: 10,
			StartsAt:      now.Add(-time.Hour),
			EndsAt:        now.Add(time.Hour),
		},
		{
			Base:          models.Base{ID: uuid.Must(uuid.NewV4())},
			ProductID:     productID,
			Title:         "Scheduled replacement",
			DiscountType:  models.OfferDiscountPercentage,
			DiscountValue: 20,
			StartsAt:      now.Add(time.Hour),
			EndsAt:        now.Add(2 * time.Hour),
		},
	}

	applyCurrentProductOffers(products, offers, index)

	if products[0].ActiveOffer == nil {
		t.Fatal("ActiveOffer is nil")
	}
	if products[0].ActiveOffer.Title != "Current" {
		t.Fatalf("ActiveOffer title = %q, want Current", products[0].ActiveOffer.Title)
	}
	if products[0].SalePrice == nil || *products[0].SalePrice != 900 {
		t.Fatalf("SalePrice = %v, want 900", products[0].SalePrice)
	}
}

func TestApplyCurrentProductOffersUsesOnlyFirstOfferPerProduct(t *testing.T) {
	productID := uuid.Must(uuid.NewV4())
	products := []models.Product{{
		Base:  models.Base{ID: productID},
		Price: 500,
	}}
	index := map[uuid.UUID]int{productID: 0}

	applyCurrentProductOffers(products, []models.ProductOffer{
		{
			Base:          models.Base{ID: uuid.Must(uuid.NewV4())},
			ProductID:     productID,
			Title:         "Newest",
			DiscountType:  models.OfferDiscountFixed,
			DiscountValue: 100,
		},
		{
			Base:          models.Base{ID: uuid.Must(uuid.NewV4())},
			ProductID:     productID,
			Title:         "Older",
			DiscountType:  models.OfferDiscountFixed,
			DiscountValue: 200,
		},
	}, index)

	if products[0].ActiveOffer == nil || products[0].ActiveOffer.Title != "Newest" {
		t.Fatalf("ActiveOffer = %#v, want Newest", products[0].ActiveOffer)
	}
	if products[0].SalePrice == nil || *products[0].SalePrice != 400 {
		t.Fatalf("SalePrice = %v, want 400", products[0].SalePrice)
	}
}
