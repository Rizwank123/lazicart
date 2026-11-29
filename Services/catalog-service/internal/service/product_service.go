package service

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/Rizwank123/LahziCart/catalog-service/internal/models"
	"github.com/Rizwank123/LahziCart/shared/storage"
	"github.com/gofrs/uuid/v5"
	"go.uber.org/zap"
	"golang.org/x/text/currency"
)

type ProductServiceImpl struct {
	repo   models.ProductRepository
	logger *zap.Logger
	store  storage.Store
}

func NewProductService(repo models.ProductRepository, logger *zap.Logger, store storage.Store) models.ProductService {
	return &ProductServiceImpl{repo: repo, logger: logger, store: store}
}

func (s *ProductServiceImpl) SaveProduct(in models.CreateProductInput) (models.Product, error) {
	if in.Name == "" {
		return models.Product{}, errors.New("name is required")
	}
	if in.Price <= 0 {
		return models.Product{}, errors.New("price must be greater than zero")
	}
	currencyCode, err := normalizeCurrency(in.Currency)
	if err != nil {
		return models.Product{}, err
	}
	in.Currency = currencyCode
	if in.Attributes == nil {
		in.Attributes = map[string]interface{}{}
	}

	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	product := models.Product{
		Name:        in.Name,
		Description: in.Description,
		Price:       in.Price,
		Currency:    in.Currency,
		CategoryID:  in.CategoryID,
		Brand:       in.Brand,
		SellerID:    in.SellerID,
		Attributes:  in.Attributes,
		IsActive:    isActive,
	}
	if err := s.repo.SaveProduct(context.Background(), &product); err != nil {
		s.logger.Error("failed to save product", zap.Error(err))
		return models.Product{}, err
	}
	return product, nil
}

func (s *ProductServiceImpl) GetProductByID(id uuid.UUID) (models.Product, error) {
	return s.repo.GetProductById(context.Background(), id)
}

func (s *ProductServiceImpl) GetProductOwnerID(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	return s.repo.GetProductOwnerID(ctx, id)
}

func (s *ProductServiceImpl) SaveReview(in models.CreateReviewInput) (models.Product, error) {
	if in.Rating < 1 || in.Rating > 5 {
		return models.Product{}, errors.New("rating must be between 1 and 5")
	}

	review := models.Review{
		ProductID: in.ProductID,
		UserID:    in.UserID,
		Rating:    in.Rating,
		Comment:   in.Comment,
		// The moderation state is decided by the server, never by the
		// client. The create input has no is_approved field for that
		// reason.
		IsApproved: true,
	}
	if err := s.repo.SaveProductReview(context.Background(), &review); err != nil {
		s.logger.Error("failed to save review", zap.Error(err))
		return models.Product{}, err
	}
	return s.repo.GetProductById(context.Background(), in.ProductID)
}

func (s *ProductServiceImpl) SaveProductImage(in models.CreateProductImageInput) (models.ProductImage, error) {
	if in.ImageURL == "" {
		return models.ProductImage{}, errors.New("image_url is required")
	}

	image := models.ProductImage{
		ProductID:    in.ProductID,
		ImageURL:     in.ImageURL,
		ThumbnailURL: in.ThumbnailURL,
		IsPrimary:    in.IsPrimary,
		DisplayOrder: in.DisplayOrder,
		MediaOwnerID: in.MediaOwnerID,
		MediaAdmin:   in.MediaAdmin,
	}
	if err := s.repo.SaveProductImage(context.Background(), &image); err != nil {
		s.logger.Error("failed to save product image", zap.Error(err))
		return models.ProductImage{}, err
	}
	return image, nil
}

func (s *ProductServiceImpl) UploadProductImage(ctx context.Context, in models.UploadProductImageInput) (models.ProductImage, error) {
	if s.store == nil {
		return models.ProductImage{}, errors.New("object storage is not configured")
	}
	if in.Image == nil {
		return models.ProductImage{}, errors.New("image is required")
	}

	product, err := s.repo.GetProductById(ctx, in.ProductID)
	if err != nil {
		return models.ProductImage{}, fmt.Errorf("product not found: %w", err)
	}
	if len(product.Images) == 0 {
		in.IsPrimary = true
	}
	if in.DisplayOrder == 0 {
		in.DisplayOrder = len(product.Images)
	}

	prefix := path.Join("products", in.ProductID.String())
	mainKey, err := newObjectKey(prefix, in.ImageExtension)
	if err != nil {
		return models.ProductImage{}, err
	}
	mainObject, err := s.store.Put(ctx, mainKey, in.Image, in.ImageSize, in.ImageContentType)
	if err != nil {
		return models.ProductImage{}, err
	}

	image := models.ProductImage{
		ProductID:    in.ProductID,
		ImageURL:     mainObject.URL,
		StorageKey:   &mainObject.Key,
		IsPrimary:    in.IsPrimary,
		DisplayOrder: in.DisplayOrder,
	}

	var thumbnailObject *storage.Object
	if in.Thumbnail != nil {
		thumbnailKey, err := newObjectKey(path.Join(prefix, "thumbnails"), in.ThumbnailExtension)
		if err != nil {
			s.cleanupStoredObject(ctx, mainObject.Key)
			return models.ProductImage{}, err
		}
		thumbnail, err := s.store.Put(ctx, thumbnailKey, in.Thumbnail, in.ThumbnailSize, in.ThumbnailContentType)
		if err != nil {
			s.cleanupStoredObject(ctx, mainObject.Key)
			return models.ProductImage{}, err
		}
		thumbnailObject = &thumbnail
		image.ThumbnailURL = &thumbnail.URL
		image.ThumbnailStorageKey = &thumbnail.Key
	}

	if err := s.repo.SaveProductImage(ctx, &image); err != nil {
		s.cleanupStoredObject(ctx, mainObject.Key)
		if thumbnailObject != nil {
			s.cleanupStoredObject(ctx, thumbnailObject.Key)
		}
		s.logger.Error("failed to save uploaded product image", zap.Error(err))
		return models.ProductImage{}, err
	}
	return image, nil
}

func (s *ProductServiceImpl) ReplaceProductImage(ctx context.Context, id uuid.UUID, in models.ReplaceProductImageInput) (models.ProductImage, error) {
	if s.store == nil {
		return models.ProductImage{}, errors.New("object storage is not configured")
	}
	if in.Image == nil {
		return models.ProductImage{}, errors.New("image is required")
	}

	existing, err := s.repo.GetImageByID(ctx, id)
	if err != nil {
		return models.ProductImage{}, err
	}

	prefix := path.Join("products", existing.ProductID.String())
	mainKey, err := newObjectKey(prefix, in.ImageExtension)
	if err != nil {
		return models.ProductImage{}, err
	}
	mainObject, err := s.store.Put(ctx, mainKey, in.Image, in.ImageSize, in.ImageContentType)
	if err != nil {
		return models.ProductImage{}, err
	}

	updated := existing
	updated.ImageURL = mainObject.URL
	updated.StorageKey = &mainObject.Key
	if in.IsPrimary != nil {
		updated.IsPrimary = *in.IsPrimary
	}
	if in.DisplayOrder != nil {
		updated.DisplayOrder = *in.DisplayOrder
	}

	var thumbnailObject *storage.Object
	if in.Thumbnail != nil {
		thumbnailKey, err := newObjectKey(path.Join(prefix, "thumbnails"), in.ThumbnailExtension)
		if err != nil {
			s.cleanupStoredObject(ctx, mainObject.Key)
			return models.ProductImage{}, err
		}
		thumbnail, err := s.store.Put(ctx, thumbnailKey, in.Thumbnail, in.ThumbnailSize, in.ThumbnailContentType)
		if err != nil {
			s.cleanupStoredObject(ctx, mainObject.Key)
			return models.ProductImage{}, err
		}
		thumbnailObject = &thumbnail
		updated.ThumbnailURL = &thumbnail.URL
		updated.ThumbnailStorageKey = &thumbnail.Key
	}

	if err := s.repo.UpdateProductImage(ctx, &updated); err != nil {
		s.cleanupStoredObject(ctx, mainObject.Key)
		if thumbnailObject != nil {
			s.cleanupStoredObject(ctx, thumbnailObject.Key)
		}
		return models.ProductImage{}, err
	}

	return updated, nil
}

func (s *ProductServiceImpl) GetReviewForProduct(productID uuid.UUID) ([]models.Product, error) {
	product, err := s.repo.GetProductById(context.Background(), productID)
	if err != nil {
		return nil, err
	}
	return []models.Product{product}, nil
}

func (s *ProductServiceImpl) GetProducts(limit, pageNo int) ([]models.Product, int64, error) {
	if limit <= 0 {
		limit = 20
	}
	if pageNo <= 0 {
		pageNo = 1
	}
	offset := int64((pageNo - 1) * limit)
	total, products, err := s.repo.GetAllProducts(context.Background(), int64(limit), offset)
	return products, total, err
}

func (s *ProductServiceImpl) UpdateProduct(id uuid.UUID, in models.UpdateProductInput) (models.Product, error) {
	product, err := s.repo.GetProductById(context.Background(), id)
	if err != nil {
		return models.Product{}, err
	}

	if in.Name != "" {
		product.Name = in.Name
	}
	if in.Description != nil {
		product.Description = in.Description
	}
	if in.Price > 0 {
		product.Price = in.Price
	}
	if in.Currency != "" {
		currencyCode, err := normalizeCurrency(in.Currency)
		if err != nil {
			return models.Product{}, err
		}
		product.Currency = currencyCode
	}
	if in.CategoryID != nil {
		product.CategoryID = in.CategoryID
	}
	if in.Brand != nil {
		product.Brand = in.Brand
	}
	if in.Attributes != nil {
		product.Attributes = in.Attributes
	}
	if in.IsActive != nil {
		product.IsActive = *in.IsActive
	}

	if err := s.repo.UpdateProduct(context.Background(), &product); err != nil {
		return models.Product{}, err
	}
	return s.repo.GetProductById(context.Background(), id)
}

func (s *ProductServiceImpl) UpdateReview(id uuid.UUID, in models.UpdateReviewInput) (models.Review, error) {
	review, err := s.repo.GetReviewByID(context.Background(), id)
	if err != nil {
		return models.Review{}, err
	}
	if in.Rating < 1 || in.Rating > 5 {
		return models.Review{}, errors.New("rating must be between 1 and 5")
	}
	review.Rating = in.Rating
	review.Comment = in.Comment
	if err := s.repo.UpdateReview(context.Background(), &review); err != nil {
		return models.Review{}, err
	}
	return s.repo.GetReviewByID(context.Background(), id)
}

func (s *ProductServiceImpl) UpdateProductImage(id uuid.UUID, in models.UpdateProductImageInput) (models.ProductImage, error) {
	ctx := context.Background()
	image, err := s.repo.GetImageByID(ctx, id)
	if err != nil {
		return models.ProductImage{}, err
	}
	if in.ImageURL != "" {
		if in.ImageURL != image.ImageURL {
			image.StorageKey = nil
		}
		image.ImageURL = in.ImageURL
	}
	if in.ThumbnailURL != nil {
		if image.ThumbnailURL == nil || *in.ThumbnailURL != *image.ThumbnailURL {
			image.ThumbnailStorageKey = nil
		}
		image.ThumbnailURL = in.ThumbnailURL
	}
	image.IsPrimary = in.IsPrimary
	image.DisplayOrder = in.DisplayOrder
	image.MediaOwnerID = in.MediaOwnerID
	image.MediaAdmin = in.MediaAdmin
	if err := s.repo.UpdateProductImage(ctx, &image); err != nil {
		return models.ProductImage{}, err
	}
	return s.repo.GetImageByID(ctx, id)
}

func (s *ProductServiceImpl) FilterProducts(in models.FilterInput, pageNo, limit int64) ([]models.Product, int64, error) {
	return s.repo.FilterProduct(context.Background(), in, pageNo, limit)
}

func (s *ProductServiceImpl) FindProductById(id uuid.UUID) (models.Product, error) {
	return s.repo.GetProductById(context.Background(), id)
}

func (s *ProductServiceImpl) FindProductImagesByProductId(productID uuid.UUID) ([]models.ProductImage, error) {
	return s.repo.GetProductImages(context.Background(), productID)
}

func (s *ProductServiceImpl) FindProductImageByID(ctx context.Context, id uuid.UUID) (models.ProductImage, error) {
	return s.repo.GetImageByID(ctx, id)
}

func (s *ProductServiceImpl) FindReviewForProduct(productID uuid.UUID) ([]models.Review, error) {
	return s.repo.GetProductReview(context.Background(), productID)
}

func (s *ProductServiceImpl) GetReviewByID(id uuid.UUID) (models.Review, error) {
	return s.repo.GetReviewByID(context.Background(), id)
}

func (s *ProductServiceImpl) DeleteProdduct(id uuid.UUID) error {
	return s.repo.DeleteProdduct(context.Background(), id)
}

func (s *ProductServiceImpl) DeleteProductImage(id uuid.UUID) error {
	return s.repo.DeleteProductImage(context.Background(), id)
}

func (s *ProductServiceImpl) DeleteReview(id uuid.UUID) error {
	return s.repo.DeleteReview(context.Background(), id)
}

func normalizeCurrency(value string) (string, error) {
	value = strings.ToUpper(strings.TrimSpace(value))
	if value == "" {
		return "INR", nil
	}
	if _, err := currency.ParseISO(value); err != nil {
		return "", fmt.Errorf("currency must be a valid ISO 4217 code")
	}
	return value, nil
}

func newObjectKey(prefix, extension string) (string, error) {
	extension = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(extension), "."))
	if extension == "" {
		return "", errors.New("image extension is required")
	}
	for _, char := range extension {
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') {
			return "", errors.New("image extension is invalid")
		}
	}
	id, err := uuid.NewV4()
	if err != nil {
		return "", fmt.Errorf("create object key: %w", err)
	}
	return path.Join(prefix, id.String()+"."+extension), nil
}

func (s *ProductServiceImpl) cleanupStoredObject(_ context.Context, key string) {
	if s.store == nil || key == "" {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.store.Delete(cleanupCtx, key); err == nil {
		return
	} else {
		s.logger.Error("failed to delete stored object", zap.String("key", key), zap.Error(err))
	}
	if err := s.repo.QueueMediaObjectDeletion(cleanupCtx, key); err != nil {
		s.logger.Error("failed to queue stored object cleanup", zap.String("key", key), zap.Error(err))
	}
}
