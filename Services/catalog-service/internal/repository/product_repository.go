package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Masterminds/squirrel"
	sq "github.com/Masterminds/squirrel"
	"github.com/Rizwank123/LahziCart/catalog-service/internal/models"
	"github.com/gofrs/uuid/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type productImageObjectKeys struct {
	StorageKey          *string `db:"storage_key"`
	ThumbnailStorageKey *string `db:"thumbnail_storage_key"`
}

type pgxProductRepository struct {
	db  *pgxpool.Pool
	sqt squirrel.StatementBuilderType
}

func NewProductRepository(db *pgxpool.Pool) models.ProductRepository {
	return &pgxProductRepository{
		db:  db,
		sqt: squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar),
	}
}

func (r *pgxProductRepository) SaveProduct(ctx context.Context, in *models.Product) error {
	if ctx == nil {
		ctx = context.Background()
	}

	attributes, err := json.Marshal(in.Attributes)
	if err != nil {
		return err
	}

	q := `
		INSERT INTO products (name, description, price, currency, category_id, brand, seller_id, attributes, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, created_at, updated_at`

	return r.db.QueryRow(ctx, q,
		in.Name,
		in.Description,
		in.Price,
		in.Currency,
		in.CategoryID,
		in.Brand,
		in.SellerID,
		attributes,
		in.IsActive,
	).Scan(&in.ID, &in.CreatedAt, &in.UpdatedAt)
}

func (r *pgxProductRepository) UpdateProduct(ctx context.Context, in *models.Product) error {
	if ctx == nil {
		ctx = context.Background()
	}

	attributes, err := json.Marshal(in.Attributes)
	if err != nil {
		return err
	}

	q := `
		UPDATE products
		SET name = $1,
			description = $2,
			price = $3,
			currency = $4,
			category_id = $5,
			brand = $6,
			attributes = $7,
			is_active = $8,
			updated_at = NOW()
		WHERE id = $9 AND deleted_at IS NULL`

	_, err = r.db.Exec(ctx, q,
		in.Name,
		in.Description,
		in.Price,
		in.Currency,
		in.CategoryID,
		in.Brand,
		attributes,
		in.IsActive,
		in.ID,
	)
	return err
}

func (r *pgxProductRepository) GetProductById(ctx context.Context, id uuid.UUID) (models.Product, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	q := `
		SELECT id, name, description, price, currency, category_id, brand, seller_id, attributes, is_active,
			created_at, updated_at, deleted_at
		FROM products
		WHERE id = $1 AND deleted_at IS NULL`

	rows, err := r.db.Query(ctx, q, id)
	if err != nil {
		return models.Product{}, err
	}

	product, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByNameLax[models.Product])
	if err != nil {
		return models.Product{}, err
	}
	product.Images, _ = r.GetProductImages(ctx, product.ID)
	product.Review, _ = r.GetProductReview(ctx, product.ID)
	products := []models.Product{product}
	if err := attachCurrentProductOffers(ctx, r.db, products); err != nil {
		return models.Product{}, err
	}
	return products[0], nil
}

func (r *pgxProductRepository) GetProductOwnerID(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	var ownerID uuid.UUID
	err := r.db.QueryRow(ctx, `
		SELECT s.user_id
		FROM products p
		JOIN sellers s ON s.id = p.seller_id
		WHERE p.id = $1
			AND p.deleted_at IS NULL
			AND s.deleted_at IS NULL
			AND s.is_active = true`, id).Scan(&ownerID)
	return ownerID, err
}

func (r *pgxProductRepository) GetAllProducts(ctx context.Context, limit, offset int64) (int64, []models.Product, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	var total int64
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE deleted_at IS NULL AND is_active = true`).Scan(&total); err != nil {
		return 0, nil, err
	}

	q := `
		SELECT id, name, description, price, currency, category_id, brand, seller_id, attributes, is_active,
			created_at, updated_at, deleted_at
		FROM products
		WHERE deleted_at IS NULL AND is_active = true
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2`

	rows, err := r.db.Query(ctx, q, limit, offset)
	if err != nil {
		return 0, nil, err
	}

	products, err := pgx.CollectRows(rows, pgx.RowToStructByNameLax[models.Product])
	if err != nil {
		return 0, nil, err
	}

	// Load images and reviews for the whole page with two queries instead of
	// two queries per product, so list responses match the detail response and
	// the client can render images and ratings on cards.
	if err := r.attachImagesAndReviews(ctx, products); err != nil {
		return 0, nil, err
	}
	if err := attachCurrentProductOffers(ctx, r.db, products); err != nil {
		return 0, nil, err
	}

	return total, products, nil
}

// attachImagesAndReviews populates Images and Review for every product in the
// slice using a single query per relation.
func (r *pgxProductRepository) attachImagesAndReviews(ctx context.Context, products []models.Product) error {
	if len(products) == 0 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	ids := make([]uuid.UUID, 0, len(products))
	index := make(map[uuid.UUID]int, len(products))
	for i := range products {
		ids = append(ids, products[i].ID)
		index[products[i].ID] = i
	}

	imageRows, err := r.db.Query(ctx, `
		SELECT id, product_id, image_url, thumbnail_url, storage_key, thumbnail_storage_key,
			media_object_id, thumbnail_media_object_id, is_primary, display_order, created_at, updated_at, deleted_at
		FROM product_images
		WHERE product_id = ANY($1) AND deleted_at IS NULL
		ORDER BY is_primary DESC, display_order ASC, created_at ASC`, ids)
	if err != nil {
		return err
	}
	images, err := pgx.CollectRows(imageRows, pgx.RowToStructByNameLax[models.ProductImage])
	if err != nil {
		return err
	}
	for _, image := range images {
		if i, ok := index[image.ProductID]; ok {
			products[i].Images = append(products[i].Images, image)
		}
	}

	reviewRows, err := r.db.Query(ctx, `
		SELECT id, product_id, user_id, rating, comment, is_approved, created_at, updated_at, deleted_at
		FROM reviews
		WHERE product_id = ANY($1) AND deleted_at IS NULL AND is_approved = true
		ORDER BY created_at DESC`, ids)
	if err != nil {
		return err
	}
	reviews, err := pgx.CollectRows(reviewRows, pgx.RowToStructByNameLax[models.Review])
	if err != nil {
		return err
	}
	for _, review := range reviews {
		if i, ok := index[review.ProductID]; ok {
			products[i].Review = append(products[i].Review, review)
		}
	}

	return nil
}

func (r *pgxProductRepository) SaveProductReview(ctx context.Context, in *models.Review) error {
	if ctx == nil {
		ctx = context.Background()
	}

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	q := `
		INSERT INTO reviews (product_id, user_id, rating, comment, is_approved)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at, updated_at`
	if err := tx.QueryRow(ctx, q, in.ProductID, in.UserID, in.Rating, in.Comment, in.IsApproved).
		Scan(&in.ID, &in.CreatedAt, &in.UpdatedAt); err != nil {
		return err
	}

	if err := refreshProductRating(ctx, tx, in.ProductID); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *pgxProductRepository) GetReviewsByProductId(ctx context.Context, productID uuid.UUID) ([]models.Review, error) {
	return r.GetProductReview(ctx, productID)
}

func (r *pgxProductRepository) GetProductReview(ctx context.Context, productID uuid.UUID) ([]models.Review, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	q := `
		SELECT id, product_id, user_id, rating, comment, is_approved, created_at, updated_at, deleted_at
		FROM reviews
		WHERE product_id = $1 AND deleted_at IS NULL AND is_approved = true
		ORDER BY created_at DESC`

	rows, err := r.db.Query(ctx, q, productID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByNameLax[models.Review])
}

func (r *pgxProductRepository) FilterProduct(ctx context.Context, in models.FilterInput, pageNo, limit int64) ([]models.Product, int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if pageNo < 1 {
		pageNo = 1
	}
	if limit < 1 {
		limit = 20
	}

	countBuilder := r.sqt.Select("COUNT(p.id)").From("products p").Where(sq.Eq{"p.deleted_at": nil, "p.is_active": true})
	dataBuilder := r.sqt.Select(`p.id, p.name, p.description, p.price, p.currency, p.category_id, p.brand, p.seller_id,
			p.attributes, p.is_active, p.created_at, p.updated_at, p.deleted_at`).
		From("products p").
		Where(sq.Eq{"p.deleted_at": nil, "p.is_active": true})
	if in.Brand != nil && *in.Brand != "" {
		countBuilder = countBuilder.Where(sq.Eq{"p.brand": *in.Brand})
		dataBuilder = dataBuilder.Where(sq.Eq{"p.brand": *in.Brand})
	}
	if len(in.CategoryIDs) > 0 {
		countBuilder = countBuilder.Where(sq.Eq{"p.category_id": in.CategoryIDs})
		dataBuilder = dataBuilder.Where(sq.Eq{"p.category_id": in.CategoryIDs})
	}
	if in.Price > 0 {
		countBuilder = countBuilder.Where(sq.LtOrEq{"p.price": in.Price})
		dataBuilder = dataBuilder.Where(sq.LtOrEq{"p.price": in.Price})
	}
	if in.Currency != "" {
		countBuilder = countBuilder.Where(sq.Eq{"p.currency": in.Currency})
		dataBuilder = dataBuilder.Where(sq.Eq{"p.currency": in.Currency})
	}

	countQuery, args, err := countBuilder.ToSql()
	if err != nil {
		return nil, 0, err
	}

	var total int64
	if err := r.db.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count query failed: %w", err)
	}

	orderBy := "p.created_at DESC"
	if len(in.SortKey) > 0 && in.SortKey[0].Key != "" {
		direction := "ASC"
		if in.SortKey[0].Val == "desc" || in.SortKey[0].Val == "DESC" {
			direction = "DESC"
		}
		switch in.SortKey[0].Key {
		case "price", "created_at", "name":
			orderBy = "p." + in.SortKey[0].Key + " " + direction
		}
	}

	offset := (pageNo - 1) * limit
	dataQuery, args, err := dataBuilder.
		OrderBy(orderBy).
		Limit(uint64(limit)).
		Offset(uint64(offset)).
		ToSql()
	if err != nil {
		return nil, 0, err
	}

	rows, err := r.db.Query(ctx, dataQuery, args...)
	if err != nil {
		return nil, total, err
	}

	products, err := pgx.CollectRows(rows, pgx.RowToStructByNameLax[models.Product])
	if err != nil {
		return nil, total, err
	}
	if err := r.attachImagesAndReviews(ctx, products); err != nil {
		return nil, total, err
	}
	if err := attachCurrentProductOffers(ctx, r.db, products); err != nil {
		return nil, total, err
	}
	return products, total, nil
}

func (r *pgxProductRepository) GetProductImages(ctx context.Context, productID uuid.UUID) ([]models.ProductImage, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	q := `
		SELECT id, product_id, image_url, thumbnail_url, storage_key, thumbnail_storage_key,
			media_object_id, thumbnail_media_object_id, is_primary, display_order, created_at, updated_at, deleted_at
		FROM product_images
		WHERE product_id = $1 AND deleted_at IS NULL
		ORDER BY is_primary DESC, display_order ASC, created_at ASC`

	rows, err := r.db.Query(ctx, q, productID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByNameLax[models.ProductImage])
}

func (r *pgxProductRepository) GetImageByID(ctx context.Context, id uuid.UUID) (models.ProductImage, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	q := `
		SELECT id, product_id, image_url, thumbnail_url, storage_key, thumbnail_storage_key,
			media_object_id, thumbnail_media_object_id, is_primary, display_order, created_at, updated_at, deleted_at
		FROM product_images
		WHERE id = $1 AND deleted_at IS NULL`

	rows, err := r.db.Query(ctx, q, id)
	if err != nil {
		return models.ProductImage{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByNameLax[models.ProductImage])
}

func (r *pgxProductRepository) GetReviewByID(ctx context.Context, id uuid.UUID) (models.Review, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	q := `
		SELECT id, product_id, user_id, rating, comment, is_approved, created_at, updated_at, deleted_at
		FROM reviews
		WHERE id = $1 AND deleted_at IS NULL`

	rows, err := r.db.Query(ctx, q, id)
	if err != nil {
		return models.Review{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByNameLax[models.Review])
}

func (r *pgxProductRepository) DeleteProdduct(ctx context.Context, id uuid.UUID) error {
	if ctx == nil {
		ctx = context.Background()
	}

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		SELECT storage_key, thumbnail_storage_key
		FROM product_images
		WHERE product_id = $1 AND deleted_at IS NULL
		FOR UPDATE`, id)
	if err != nil {
		return err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowToStructByNameLax[productImageObjectKeys])
	if err != nil {
		return err
	}
	for _, image := range keys {
		if err := queueMediaObjectDeletions(ctx, tx, image.StorageKey, image.ThumbnailStorageKey); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx, `UPDATE products SET deleted_at = NOW() WHERE id = $1 AND deleted_at IS NULL`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE product_images
		SET deleted_at = NOW(),
			media_object_id = NULL,
			thumbnail_media_object_id = NULL
		WHERE product_id = $1 AND deleted_at IS NULL`, id); err != nil {
		return err
	}
	// Product deletion is a soft delete, so the database foreign-key cascade
	// does not remove its offers. Retire them in the same transaction to avoid
	// leaving enabled seller offers for a product that no longer exists.
	if _, err := tx.Exec(ctx, `
		UPDATE product_offers
		SET is_active = false, deleted_at = NOW(), updated_at = NOW()
		WHERE product_id = $1 AND deleted_at IS NULL`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *pgxProductRepository) DeleteProductImage(ctx context.Context, id uuid.UUID) error {
	if ctx == nil {
		ctx = context.Background()
	}

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var image struct {
		ProductID           uuid.UUID `db:"product_id"`
		StorageKey          *string   `db:"storage_key"`
		ThumbnailStorageKey *string   `db:"thumbnail_storage_key"`
		IsPrimary           bool      `db:"is_primary"`
	}
	err = tx.QueryRow(ctx, `
		SELECT product_id, storage_key, thumbnail_storage_key, is_primary
		FROM product_images
		WHERE id = $1 AND deleted_at IS NULL
		FOR UPDATE`, id).Scan(&image.ProductID, &image.StorageKey, &image.ThumbnailStorageKey, &image.IsPrimary)
	if err != nil {
		return err
	}
	if err := queueMediaObjectDeletions(ctx, tx, image.StorageKey, image.ThumbnailStorageKey); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE product_images
		SET deleted_at = NOW(),
			media_object_id = NULL,
			thumbnail_media_object_id = NULL
		WHERE id = $1`, id); err != nil {
		return err
	}
	if image.IsPrimary {
		if err := promoteNextPrimaryImage(ctx, tx, image.ProductID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (r *pgxProductRepository) DeleteReview(ctx context.Context, id uuid.UUID) error {
	if ctx == nil {
		ctx = context.Background()
	}

	review, err := r.GetReviewByID(ctx, id)
	if err != nil {
		return err
	}

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `UPDATE reviews SET deleted_at = NOW() WHERE id = $1`, id); err != nil {
		return err
	}
	if err := refreshProductRating(ctx, tx, review.ProductID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *pgxProductRepository) SaveProductImage(ctx context.Context, in *models.ProductImage) error {
	if ctx == nil {
		ctx = context.Background()
	}

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	mediaObjectID, err := resolveMediaObjectID(ctx, tx, in.ImageURL, in.MediaOwnerID, in.MediaAdmin)
	if err != nil {
		return err
	}
	thumbnailMediaObjectID, err := resolveMediaObjectID(ctx, tx, thumbnailURL(in.ThumbnailURL), in.MediaOwnerID, in.MediaAdmin)
	if err != nil {
		return err
	}

	if in.IsPrimary {
		if _, err := tx.Exec(ctx, `
			UPDATE product_images
			SET is_primary = false, updated_at = NOW()
			WHERE product_id = $1 AND id <> $2 AND is_primary = true AND deleted_at IS NULL`, in.ProductID, in.ID); err != nil {
			return err
		}
	}

	q := `
		INSERT INTO product_images (
			product_id, image_url, thumbnail_url, storage_key, thumbnail_storage_key,
			media_object_id, thumbnail_media_object_id, is_primary, display_order
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, created_at, updated_at`

	if err := tx.QueryRow(ctx, q,
		in.ProductID,
		in.ImageURL,
		in.ThumbnailURL,
		in.StorageKey,
		in.ThumbnailStorageKey,
		mediaObjectID,
		thumbnailMediaObjectID,
		in.IsPrimary,
		in.DisplayOrder,
	).Scan(&in.ID, &in.CreatedAt, &in.UpdatedAt); err != nil {
		return err
	}
	in.MediaObjectID = mediaObjectID
	in.ThumbnailMediaObjectID = thumbnailMediaObjectID
	return tx.Commit(ctx)
}

func (r *pgxProductRepository) UpdateProductImage(ctx context.Context, in *models.ProductImage) error {
	if ctx == nil {
		ctx = context.Background()
	}

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var existing struct {
		ProductID           uuid.UUID `db:"product_id"`
		StorageKey          *string   `db:"storage_key"`
		ThumbnailStorageKey *string   `db:"thumbnail_storage_key"`
		IsPrimary           bool      `db:"is_primary"`
	}
	err = tx.QueryRow(ctx, `
		SELECT product_id, storage_key, thumbnail_storage_key, is_primary
		FROM product_images
		WHERE id = $1 AND deleted_at IS NULL
		FOR UPDATE`, in.ID).Scan(
		&existing.ProductID,
		&existing.StorageKey,
		&existing.ThumbnailStorageKey,
		&existing.IsPrimary,
	)
	if err != nil {
		return err
	}

	mediaObjectID, err := resolveMediaObjectID(ctx, tx, in.ImageURL, in.MediaOwnerID, in.MediaAdmin)
	if err != nil {
		return err
	}
	thumbnailMediaObjectID, err := resolveMediaObjectID(ctx, tx, thumbnailURL(in.ThumbnailURL), in.MediaOwnerID, in.MediaAdmin)
	if err != nil {
		return err
	}

	if existing.StorageKey != nil && (in.StorageKey == nil || *existing.StorageKey != *in.StorageKey) {
		if err := queueMediaObjectDeletions(ctx, tx, existing.StorageKey); err != nil {
			return err
		}
	}
	if existing.ThumbnailStorageKey != nil && (in.ThumbnailStorageKey == nil || *existing.ThumbnailStorageKey != *in.ThumbnailStorageKey) {
		if err := queueMediaObjectDeletions(ctx, tx, existing.ThumbnailStorageKey); err != nil {
			return err
		}
	}

	if in.IsPrimary {
		if _, err := tx.Exec(ctx, `
			UPDATE product_images
			SET is_primary = false, updated_at = NOW()
			WHERE product_id = $1 AND id <> $2 AND is_primary = true AND deleted_at IS NULL`, existing.ProductID, in.ID); err != nil {
			return err
		}
	}

	q := `
		UPDATE product_images
		SET image_url = $1,
			thumbnail_url = $2,
			storage_key = $3,
			thumbnail_storage_key = $4,
			media_object_id = $5,
			thumbnail_media_object_id = $6,
			is_primary = $7,
			display_order = $8,
			updated_at = NOW()
		WHERE id = $9 AND deleted_at IS NULL`

	if _, err := tx.Exec(ctx, q,
		in.ImageURL,
		in.ThumbnailURL,
		in.StorageKey,
		in.ThumbnailStorageKey,
		mediaObjectID,
		thumbnailMediaObjectID,
		in.IsPrimary,
		in.DisplayOrder,
		in.ID,
	); err != nil {
		return err
	}
	in.MediaObjectID = mediaObjectID
	in.ThumbnailMediaObjectID = thumbnailMediaObjectID
	if existing.IsPrimary && !in.IsPrimary {
		if err := promoteNextPrimaryImage(ctx, tx, existing.ProductID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (r *pgxProductRepository) UpdateReview(ctx context.Context, in *models.Review) error {
	if ctx == nil {
		ctx = context.Background()
	}

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	q := `
		UPDATE reviews
		SET rating = $1, comment = $2, updated_at = NOW()
		WHERE id = $3 AND deleted_at IS NULL`
	if _, err := tx.Exec(ctx, q, in.Rating, in.Comment, in.ID); err != nil {
		return err
	}
	if err := refreshProductRating(ctx, tx, in.ProductID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func resolveMediaObjectID(ctx context.Context, tx pgx.Tx, publicURL string, ownerID *uuid.UUID, admin bool) (*uuid.UUID, error) {
	publicURL = strings.TrimSpace(publicURL)
	if publicURL == "" {
		return nil, nil
	}

	var object struct {
		ID        uuid.UUID  `db:"id"`
		OwnerID   uuid.UUID  `db:"owner_id"`
		DeletedAt *time.Time `db:"deleted_at"`
	}
	err := tx.QueryRow(ctx, `
		SELECT id, owner_id, deleted_at
		FROM media_objects
		WHERE public_url = $1
		FOR KEY SHARE`, publicURL).Scan(&object.ID, &object.OwnerID, &object.DeletedAt)
	if err == pgx.ErrNoRows {
		// URLs that are not in the generic media registry are external URLs.
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if object.DeletedAt != nil {
		return nil, models.ErrMediaObjectNotFound
	}
	if !admin && (ownerID == nil || object.OwnerID != *ownerID) {
		return nil, models.ErrMediaObjectForbidden
	}
	return &object.ID, nil
}

func thumbnailURL(url *string) string {
	if url == nil {
		return ""
	}
	return *url
}

func queueMediaObjectDeletions(ctx context.Context, tx pgx.Tx, keys ...*string) error {
	for _, key := range keys {
		if key == nil || strings.TrimSpace(*key) == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO media_object_deletions (object_key)
			VALUES ($1)
			ON CONFLICT (object_key) DO NOTHING`, *key); err != nil {
			return err
		}
	}
	return nil
}

func promoteNextPrimaryImage(ctx context.Context, tx pgx.Tx, productID uuid.UUID) error {
	_, err := tx.Exec(ctx, `
		UPDATE product_images
		SET is_primary = true, updated_at = NOW()
		WHERE id = (
			SELECT id
			FROM product_images
			WHERE product_id = $1 AND deleted_at IS NULL AND is_primary = false
			ORDER BY display_order ASC, created_at ASC, id ASC
			LIMIT 1
		)
		AND NOT EXISTS (
			SELECT 1
			FROM product_images
			WHERE product_id = $1 AND deleted_at IS NULL AND is_primary = true
		)`, productID)
	return err
}

func (r *pgxProductRepository) ClaimMediaObjectDeletions(ctx context.Context, limit int, lease time.Duration) ([]models.MediaObjectDeletion, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if limit <= 0 {
		limit = 100
	}
	if lease <= 0 {
		lease = 5 * time.Minute
	}
	rows, err := r.db.Query(ctx, `
		WITH candidates AS (
			SELECT id
			FROM media_object_deletions
			WHERE available_at <= NOW()
				AND (claimed_until IS NULL OR claimed_until <= NOW())
			ORDER BY available_at ASC, created_at ASC, id ASC
			FOR UPDATE SKIP LOCKED
			LIMIT $1
		)
		UPDATE media_object_deletions AS deletion
		SET claimed_until = NOW() + ($2 * INTERVAL '1 millisecond'),
			attempts = deletion.attempts + 1
		FROM candidates
		WHERE deletion.id = candidates.id
		RETURNING deletion.id, deletion.object_key, deletion.attempts`,
		limit, lease.Milliseconds())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByNameLax[models.MediaObjectDeletion])
}

func (r *pgxProductRepository) CompleteMediaObjectDeletion(ctx context.Context, id uuid.UUID) error {
	if ctx == nil {
		ctx = context.Background()
	}
	_, err := r.db.Exec(ctx, `DELETE FROM media_object_deletions WHERE id = $1`, id)
	return err
}

func (r *pgxProductRepository) FailMediaObjectDeletion(ctx context.Context, id uuid.UUID, message string, nextAttempt time.Time) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if runes := []rune(message); len(runes) > 2000 {
		message = string(runes[:2000])
	}
	_, err := r.db.Exec(ctx, `
		UPDATE media_object_deletions
		SET last_error = $2,
			available_at = $3,
			claimed_until = NULL
		WHERE id = $1`, id, message, nextAttempt.UTC())
	return err
}

func (r *pgxProductRepository) QueueMediaObjectDeletion(ctx context.Context, key string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO media_object_deletions (object_key, available_at)
		VALUES ($1, NOW())
		ON CONFLICT (object_key) DO NOTHING`, key)
	return err
}

func refreshProductRating(ctx context.Context, tx pgx.Tx, productID uuid.UUID) error {
	q := `
		INSERT INTO product_ratings (product_id, average_rating, total_reviews)
		SELECT $1, COALESCE(AVG(rating), 0), COUNT(*)
		FROM reviews
		WHERE product_id = $1 AND deleted_at IS NULL AND is_approved = true
		ON CONFLICT (product_id)
		DO UPDATE SET average_rating = EXCLUDED.average_rating, total_reviews = EXCLUDED.total_reviews`
	_, err := tx.Exec(ctx, q, productID)
	return err
}
