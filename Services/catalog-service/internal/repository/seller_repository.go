package repository

import (
	"context"
	"math"

	"github.com/Rizwank123/LahziCart/catalog-service/internal/models"
	"github.com/gofrs/uuid/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type productOfferQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

type pgxSellerRepository struct {
	db          *pgxpool.Pool
	productRepo *pgxProductRepository
}

func NewSellerRepository(db *pgxpool.Pool) models.SellerRepository {
	return &pgxSellerRepository{
		db:          db,
		productRepo: &pgxProductRepository{db: db},
	}
}

func (r *pgxSellerRepository) GetSellerByUserID(ctx context.Context, userID uuid.UUID) (models.Seller, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, user_id, business_name, description, is_active, created_at, updated_at, deleted_at
		FROM sellers
		WHERE user_id = $1 AND deleted_at IS NULL`, userID)
	if err != nil {
		return models.Seller{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByNameLax[models.Seller])
}

func (r *pgxSellerRepository) UpsertSeller(ctx context.Context, seller *models.Seller) error {
	if ctx == nil {
		ctx = context.Background()
	}
	return r.db.QueryRow(ctx, `
		INSERT INTO sellers (user_id, business_name, description, is_active)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id) DO UPDATE
		SET business_name = EXCLUDED.business_name,
			description = EXCLUDED.description,
			deleted_at = NULL,
			updated_at = NOW()
		RETURNING id, user_id, business_name, description, is_active, created_at, updated_at, deleted_at`,
		seller.UserID,
		seller.BusinessName,
		seller.Description,
		seller.IsActive,
	).Scan(
		&seller.ID,
		&seller.UserID,
		&seller.BusinessName,
		&seller.Description,
		&seller.IsActive,
		&seller.CreatedAt,
		&seller.UpdatedAt,
		&seller.DeletedAt,
	)
}

func (r *pgxSellerRepository) ListSellerProducts(ctx context.Context, sellerID uuid.UUID, limit, offset int64, admin bool) ([]models.Product, int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if limit <= 0 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	var total int64
	if err := r.db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM products
		WHERE deleted_at IS NULL AND ($2 OR seller_id = $1)`, sellerID, admin).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.db.Query(ctx, `
		SELECT id, name, description, price, currency, category_id, brand, seller_id, attributes, is_active,
			created_at, updated_at, deleted_at
		FROM products
		WHERE deleted_at IS NULL AND ($2 OR seller_id = $1)
		ORDER BY created_at DESC
		LIMIT $3 OFFSET $4`, sellerID, admin, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	products, err := pgx.CollectRows(rows, pgx.RowToStructByNameLax[models.Product])
	if err != nil {
		return nil, 0, err
	}
	if err := r.productRepo.attachImagesAndReviews(ctx, products); err != nil {
		return nil, 0, err
	}
	if err := attachCurrentProductOffers(ctx, r.db, products); err != nil {
		return nil, 0, err
	}
	return products, total, nil
}

func (r *pgxSellerRepository) GetSellerProduct(ctx context.Context, productID, sellerID uuid.UUID, admin bool) (models.Product, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, name, description, price, currency, category_id, brand, seller_id, attributes, is_active,
			created_at, updated_at, deleted_at
		FROM products
		WHERE id = $1 AND deleted_at IS NULL AND ($3 OR seller_id = $2)`, productID, sellerID, admin)
	if err != nil {
		return models.Product{}, err
	}
	product, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByNameLax[models.Product])
	if err != nil {
		return models.Product{}, err
	}
	products := []models.Product{product}
	if err := r.productRepo.attachImagesAndReviews(ctx, products); err != nil {
		return models.Product{}, err
	}
	if err := attachCurrentProductOffers(ctx, r.db, products); err != nil {
		return models.Product{}, err
	}
	return products[0], nil
}

func (r *pgxSellerRepository) SetSellerProductStatus(ctx context.Context, productID, sellerID uuid.UUID, isActive bool, admin bool) (models.Product, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	rows, err := r.db.Query(ctx, `
		UPDATE products
		SET is_active = $1, updated_at = NOW()
		WHERE id = $2 AND deleted_at IS NULL AND ($4 OR seller_id = $3)
		RETURNING id, name, description, price, currency, category_id, brand, seller_id, attributes, is_active,
			created_at, updated_at, deleted_at`, isActive, productID, sellerID, admin)
	if err != nil {
		return models.Product{}, err
	}
	product, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByNameLax[models.Product])
	if err != nil {
		return models.Product{}, err
	}
	products := []models.Product{product}
	if err := r.productRepo.attachImagesAndReviews(ctx, products); err != nil {
		return models.Product{}, err
	}
	if err := attachCurrentProductOffers(ctx, r.db, products); err != nil {
		return models.Product{}, err
	}
	return products[0], nil
}

func (r *pgxSellerRepository) CreateProductOffer(ctx context.Context, offer *models.ProductOffer) error {
	if ctx == nil {
		ctx = context.Background()
	}
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var productID uuid.UUID
	if err := tx.QueryRow(ctx, `
		SELECT id
		FROM products
		WHERE id = $1 AND seller_id = $2 AND deleted_at IS NULL
		FOR UPDATE`, offer.ProductID, offer.SellerID).Scan(&productID); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO product_offers (
			product_id, seller_id, title, discount_type, discount_value, starts_at, ends_at, is_active
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at, updated_at`,
		offer.ProductID,
		offer.SellerID,
		offer.Title,
		offer.DiscountType,
		offer.DiscountValue,
		offer.StartsAt,
		offer.EndsAt,
		offer.IsActive,
	).Scan(&offer.ID, &offer.CreatedAt, &offer.UpdatedAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *pgxSellerRepository) ListSellerOffers(ctx context.Context, sellerID uuid.UUID, limit, offset int64, admin bool) ([]models.ProductOffer, int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if limit <= 0 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	var total int64
	if err := r.db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM product_offers
		WHERE deleted_at IS NULL AND ($2 OR seller_id = $1)`, sellerID, admin).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, product_id, seller_id, title, discount_type, discount_value, starts_at, ends_at, is_active,
			created_at, updated_at, deleted_at
		FROM product_offers
		WHERE deleted_at IS NULL AND ($2 OR seller_id = $1)
		ORDER BY created_at DESC
		LIMIT $3 OFFSET $4`, sellerID, admin, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	offers, err := pgx.CollectRows(rows, pgx.RowToStructByNameLax[models.ProductOffer])
	return offers, total, err
}

func (r *pgxSellerRepository) SetProductOfferStatus(ctx context.Context, offerID, sellerID uuid.UUID, isActive bool, admin bool) (models.ProductOffer, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return models.ProductOffer{}, err
	}
	defer tx.Rollback(ctx)

	// All offer mutations lock the product before an offer row. Keeping that
	// order prevents deadlocks between create, activate and delete.
	var productID uuid.UUID
	if err := tx.QueryRow(ctx, `
		SELECT product_id
		FROM product_offers
		WHERE id = $1 AND deleted_at IS NULL AND ($3 OR seller_id = $2)`, offerID, sellerID, admin).Scan(&productID); err != nil {
		return models.ProductOffer{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT id FROM products WHERE id = $1 FOR UPDATE`, productID); err != nil {
		return models.ProductOffer{}, err
	}

	var existing models.ProductOffer
	if err := tx.QueryRow(ctx, `
		SELECT id, product_id, seller_id, title, discount_type, discount_value, starts_at, ends_at, is_active,
			created_at, updated_at, deleted_at
		FROM product_offers
		WHERE id = $1 AND deleted_at IS NULL AND ($3 OR seller_id = $2)
		FOR UPDATE`, offerID, sellerID, admin).Scan(
		&existing.ID,
		&existing.ProductID,
		&existing.SellerID,
		&existing.Title,
		&existing.DiscountType,
		&existing.DiscountValue,
		&existing.StartsAt,
		&existing.EndsAt,
		&existing.IsActive,
		&existing.CreatedAt,
		&existing.UpdatedAt,
		&existing.DeletedAt,
	); err != nil {
		return models.ProductOffer{}, err
	}
	rows, err := tx.Query(ctx, `
		UPDATE product_offers
		SET is_active = $1, updated_at = NOW()
		WHERE id = $2 AND deleted_at IS NULL AND ($4 OR seller_id = $3)
		RETURNING id, product_id, seller_id, title, discount_type, discount_value, starts_at, ends_at, is_active,
			created_at, updated_at, deleted_at`, isActive, offerID, sellerID, admin)
	if err != nil {
		return models.ProductOffer{}, err
	}
	offer, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByNameLax[models.ProductOffer])
	if err != nil {
		return models.ProductOffer{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return models.ProductOffer{}, err
	}
	return offer, nil
}

func (r *pgxSellerRepository) DeleteProductOffer(ctx context.Context, offerID, sellerID uuid.UUID, admin bool) error {
	if ctx == nil {
		ctx = context.Background()
	}
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var productID uuid.UUID
	if err := tx.QueryRow(ctx, `
		SELECT product_id
		FROM product_offers
		WHERE id = $1 AND deleted_at IS NULL AND ($3 OR seller_id = $2)`, offerID, sellerID, admin).Scan(&productID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT id FROM products WHERE id = $1 FOR UPDATE`, productID); err != nil {
		return err
	}
	result, err := tx.Exec(ctx, `
		UPDATE product_offers
		SET is_active = false, deleted_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL AND ($3 OR seller_id = $2)`, offerID, sellerID, admin)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return nil
}

func attachCurrentProductOffers(ctx context.Context, db productOfferQuerier, products []models.Product) error {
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

	rows, err := db.Query(ctx, `
		SELECT id, product_id, seller_id, title, discount_type, discount_value, starts_at, ends_at, is_active,
			created_at, updated_at, deleted_at
		FROM product_offers
		WHERE product_id = ANY($1)
			AND deleted_at IS NULL
			AND is_active = true
			AND starts_at <= NOW()
			AND ends_at > NOW()
		ORDER BY starts_at DESC, created_at DESC`, ids)
	if err != nil {
		return err
	}
	offers, err := pgx.CollectRows(rows, pgx.RowToStructByNameLax[models.ProductOffer])
	if err != nil {
		return err
	}
	applyCurrentProductOffers(products, offers, index)
	return nil
}

func applyCurrentProductOffers(products []models.Product, offers []models.ProductOffer, index map[uuid.UUID]int) {
	for _, offer := range offers {
		position, ok := index[offer.ProductID]
		if !ok || products[position].ActiveOffer != nil {
			continue
		}
		// Offers may overlap when a seller schedules a replacement. The
		// effective offer is the most recently started enabled window, so a
		// future offer does not remove the current one before it begins.
		offerCopy := offer
		products[position].ActiveOffer = &offerCopy
		salePrice := discountedPrice(products[position].Price, offerCopy)
		products[position].SalePrice = &salePrice
	}
}

func discountedPrice(price float64, offer models.ProductOffer) float64 {
	discount := offer.DiscountValue
	if offer.DiscountType == models.OfferDiscountPercentage {
		discount = price * discount / 100
	} else if discount > price {
		// A later price reduction must never turn a fixed discount into a
		// negative price or an accidental 100% discount.
		discount = price
	}
	salePrice := price - discount
	if salePrice < 0 {
		salePrice = 0
	}
	return math.Round(salePrice*100) / 100
}
