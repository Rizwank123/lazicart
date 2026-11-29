package repository

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/gofrs/uuid/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAdminSellerRepositoryBypassesOwnership(t *testing.T) {
	dsn := os.Getenv("CATALOG_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CATALOG_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}
	defer pool.Close()

	ownerID := uuid.Must(uuid.NewV4())
	sellerID := uuid.Must(uuid.NewV4())
	productID := uuid.Must(uuid.NewV4())
	offerID := uuid.Must(uuid.NewV4())
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM product_offers WHERE id = $1`, offerID)
		_, _ = pool.Exec(ctx, `DELETE FROM products WHERE id = $1`, productID)
		_, _ = pool.Exec(ctx, `DELETE FROM sellers WHERE id = $1`, sellerID)
	})

	if _, err := pool.Exec(ctx, `
		INSERT INTO sellers (id, user_id, business_name)
		VALUES ($1, $2, 'Admin integration seller')`, sellerID, ownerID); err != nil {
		t.Fatalf("insert seller: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO products (id, name, price, currency, seller_id)
		VALUES ($1, 'Admin integration product', 100, 'INR', $2)`, productID, sellerID); err != nil {
		t.Fatalf("insert product: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO product_offers (
			id, product_id, seller_id, title, discount_type, discount_value, starts_at, ends_at
		)
		VALUES (
			$1, $2, $3, 'Admin integration offer', 'percentage', 10,
			NOW() - INTERVAL '1 hour', NOW() + INTERVAL '1 hour'
		)`, offerID, productID, sellerID); err != nil {
		t.Fatalf("insert offer: %v", err)
	}

	repo := NewSellerRepository(pool)
	if _, err := repo.GetSellerProduct(ctx, productID, uuid.Nil, true); err != nil {
		t.Fatalf("admin GetSellerProduct() error = %v", err)
	}
	if _, err := repo.SetSellerProductStatus(ctx, productID, uuid.Nil, false, true); err != nil {
		t.Fatalf("admin SetSellerProductStatus() error = %v", err)
	}
	if _, err := repo.SetProductOfferStatus(ctx, offerID, uuid.Nil, false, true); err != nil {
		t.Fatalf("admin SetProductOfferStatus() error = %v", err)
	}
	products, total, err := repo.ListSellerProducts(ctx, uuid.Nil, 20, 0, true)
	if err != nil {
		t.Fatalf("admin ListSellerProducts() error = %v", err)
	}
	if total < 1 || len(products) < 1 {
		t.Fatal("admin ListSellerProducts() did not return seller products")
	}
	offers, offerTotal, err := repo.ListSellerOffers(ctx, uuid.Nil, 20, 0, true)
	if err != nil {
		t.Fatalf("admin ListSellerOffers() error = %v", err)
	}
	if offerTotal < 1 || len(offers) < 1 {
		t.Fatal("admin ListSellerOffers() did not return seller offers")
	}

	if _, err := repo.GetSellerProduct(ctx, productID, uuid.Must(uuid.NewV4()), false); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("cross-seller GetSellerProduct() error = %v, want %v", err, pgx.ErrNoRows)
	}
	if _, err := repo.SetSellerProductStatus(ctx, productID, uuid.Must(uuid.NewV4()), true, false); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("cross-seller SetSellerProductStatus() error = %v, want %v", err, pgx.ErrNoRows)
	}

}
