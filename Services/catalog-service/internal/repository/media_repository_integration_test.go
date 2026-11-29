package repository

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Rizwank123/LahziCart/catalog-service/internal/models"
	"github.com/gofrs/uuid/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMediaCleanupClaimsAreLeasedAndRetriedWithBackoff(t *testing.T) {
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

	firstKey := "media/integration/claim-first-" + uuid.Must(uuid.NewV4()).String() + ".jpg"
	secondKey := "media/integration/claim-second-" + uuid.Must(uuid.NewV4()).String() + ".jpg"
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM media_object_deletions WHERE object_key = ANY($1)`, []string{firstKey, secondKey})
	})

	repo := NewProductRepository(pool)
	if err := repo.QueueMediaObjectDeletion(ctx, firstKey); err != nil {
		t.Fatalf("queue first cleanup: %v", err)
	}
	if err := repo.QueueMediaObjectDeletion(ctx, secondKey); err != nil {
		t.Fatalf("queue second cleanup: %v", err)
	}

	first, err := repo.ClaimMediaObjectDeletions(ctx, 1, 5*time.Minute)
	if err != nil {
		t.Fatalf("claim first cleanup: %v", err)
	}
	second, err := repo.ClaimMediaObjectDeletions(ctx, 1, 5*time.Minute)
	if err != nil {
		t.Fatalf("claim second cleanup: %v", err)
	}
	if len(first) != 1 || len(second) != 1 || first[0].ID == second[0].ID {
		t.Fatalf("claimed jobs = %#v, %#v; want distinct leases", first, second)
	}

	nextAttempt := time.Now().Add(time.Hour)
	if err := repo.FailMediaObjectDeletion(ctx, first[0].ID, "temporary failure", nextAttempt); err != nil {
		t.Fatalf("fail cleanup job: %v", err)
	}
	available, err := repo.ClaimMediaObjectDeletions(ctx, 10, 5*time.Minute)
	if err != nil {
		t.Fatalf("claim available cleanup jobs: %v", err)
	}
	for _, job := range available {
		if job.ID == first[0].ID {
			t.Fatal("backed-off cleanup job was claimed immediately")
		}
	}
}

func TestProductDeletionRetiresOffers(t *testing.T) {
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
		VALUES ($1, $2, 'Integration seller')`, sellerID, ownerID); err != nil {
		t.Fatalf("insert seller: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO products (id, name, price, currency, seller_id)
		VALUES ($1, 'Integration product', 100, 'INR', $2)`, productID, sellerID); err != nil {
		t.Fatalf("insert product: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO product_offers (
			id, product_id, seller_id, title, discount_type, discount_value, starts_at, ends_at
		)
		VALUES ($1, $2, $3, 'Integration offer', 'percentage', 10, NOW() - INTERVAL '1 hour', NOW() + INTERVAL '1 hour')`,
		offerID, productID, sellerID); err != nil {
		t.Fatalf("insert offer: %v", err)
	}

	repo := NewProductRepository(pool)
	if err := repo.DeleteProdduct(ctx, productID); err != nil {
		t.Fatalf("DeleteProdduct() error = %v", err)
	}
	var isActive bool
	var deleted bool
	if err := pool.QueryRow(ctx, `
		SELECT is_active, deleted_at IS NOT NULL
		FROM product_offers
		WHERE id = $1`, offerID).Scan(&isActive, &deleted); err != nil {
		t.Fatalf("read retired offer: %v", err)
	}
	if isActive || !deleted {
		t.Fatalf("offer active = %v, deleted = %v; want inactive and deleted", isActive, deleted)
	}
}

func TestMediaObjectDeletionHonorsProductReferences(t *testing.T) {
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
	mediaID := uuid.Must(uuid.NewV4())
	imageID := uuid.Must(uuid.NewV4())
	objectKey := "media/" + ownerID.String() + "/integration.jpg"
	publicURL := "http://cdn.example.com/" + objectKey

	cleanup := func() {
		_, _ = pool.Exec(ctx, `DELETE FROM media_object_deletions WHERE object_key = $1`, objectKey)
		_, _ = pool.Exec(ctx, `DELETE FROM product_images WHERE id = $1`, imageID)
		_, _ = pool.Exec(ctx, `DELETE FROM products WHERE id = $1`, productID)
		_, _ = pool.Exec(ctx, `DELETE FROM sellers WHERE id = $1`, sellerID)
		_, _ = pool.Exec(ctx, `DELETE FROM media_objects WHERE id = $1`, mediaID)
	}
	t.Cleanup(cleanup)

	if _, err := pool.Exec(ctx, `
		INSERT INTO sellers (id, user_id, business_name)
		VALUES ($1, $2, 'Integration seller')`, sellerID, ownerID); err != nil {
		t.Fatalf("insert seller: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO products (id, name, price, currency, seller_id)
		VALUES ($1, 'Integration product', 100, 'INR', $2)`, productID, sellerID); err != nil {
		t.Fatalf("insert product: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO media_objects (id, owner_id, object_key, public_url, content_type, size)
		VALUES ($1, $2, $3, $4, 'image/jpeg', 5)`, mediaID, ownerID, objectKey, publicURL); err != nil {
		t.Fatalf("insert media object: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO product_images (id, product_id, image_url, media_object_id)
		VALUES ($1, $2, $3, $4)`, imageID, productID, publicURL, mediaID); err != nil {
		t.Fatalf("insert product image: %v", err)
	}

	repo := NewMediaRepository(pool)
	if err := repo.DeleteMediaObject(ctx, objectKey, ownerID); !errors.Is(err, models.ErrMediaObjectReferenced) {
		t.Fatalf("DeleteMediaObject() error = %v, want %v", err, models.ErrMediaObjectReferenced)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE product_images
		SET deleted_at = NOW(), media_object_id = NULL
		WHERE id = $1`, imageID); err != nil {
		t.Fatalf("release product image reference: %v", err)
	}
	if err := repo.DeleteMediaObject(ctx, objectKey, ownerID); err != nil {
		t.Fatalf("DeleteMediaObject() error = %v", err)
	}
	var queued bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM media_object_deletions WHERE object_key = $1)`, objectKey).Scan(&queued); err != nil {
		t.Fatalf("check cleanup queue: %v", err)
	}
	if !queued {
		t.Fatal("DeleteMediaObject() did not queue object cleanup")
	}
}
