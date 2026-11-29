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
)

type MediaServiceImpl struct {
	store  storage.Store
	repo   models.MediaRepository
	logger *zap.Logger
}

func NewMediaService(store storage.Store, repo models.MediaRepository, loggers ...*zap.Logger) models.MediaService {
	logger := zap.NewNop()
	if len(loggers) > 0 && loggers[0] != nil {
		logger = loggers[0]
	}
	return &MediaServiceImpl{store: store, repo: repo, logger: logger}
}

func (s *MediaServiceImpl) UploadImage(ctx context.Context, in models.UploadMediaImageInput) (models.MediaImage, error) {
	if s.store == nil {
		return models.MediaImage{}, errors.New("object storage is not configured")
	}
	if s.repo == nil {
		return models.MediaImage{}, errors.New("media repository is not configured")
	}
	if in.Image == nil {
		return models.MediaImage{}, errors.New("image is required")
	}

	ownerID, err := normalizeMediaOwnerID(in.OwnerID)
	if err != nil {
		return models.MediaImage{}, err
	}
	folder := sanitizeMediaFolder(in.Folder)
	key, err := newObjectKey(path.Join("media", ownerID.String(), folder), in.Extension)
	if err != nil {
		return models.MediaImage{}, err
	}
	object, err := s.store.Put(ctx, key, in.Image, in.ImageSize, in.ContentType)
	if err != nil {
		return models.MediaImage{}, err
	}

	mediaObject := models.MediaObject{
		OwnerID:     ownerID,
		ObjectKey:   object.Key,
		PublicURL:   object.URL,
		ContentType: object.ContentType,
		Size:        object.Size,
	}
	if err := s.repo.SaveMediaObject(ctx, &mediaObject); err != nil {
		s.compensateUploadedObject(ctx, object.Key)
		return models.MediaImage{}, fmt.Errorf("persist media object: %w", err)
	}
	return models.MediaImage{
		ID:          mediaObject.ID,
		Key:         mediaObject.ObjectKey,
		URL:         mediaObject.PublicURL,
		ContentType: mediaObject.ContentType,
		Size:        mediaObject.Size,
	}, nil
}

func (s *MediaServiceImpl) DeleteImage(ctx context.Context, key, ownerID string) error {
	if s.repo == nil {
		return errors.New("media repository is not configured")
	}
	owner, err := normalizeMediaOwnerID(ownerID)
	if err != nil {
		return err
	}
	key = strings.TrimSpace(key)
	prefix := path.Join("media", owner.String()) + "/"
	if !strings.HasPrefix(key, prefix) || strings.Contains(key, "..") {
		return models.ErrInvalidMediaObject
	}
	return s.repo.DeleteMediaObject(ctx, key, owner)
}

func (s *MediaServiceImpl) compensateUploadedObject(ctx context.Context, key string) {
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.store.Delete(cleanupCtx, key); err == nil {
		return
	} else {
		s.logger.Error("failed to compensate uploaded media object", zap.String("key", key), zap.Error(err))
	}
	if err := s.repo.QueueMediaObjectDeletion(ctx, key); err != nil {
		s.logger.Error("failed to queue media object compensation", zap.String("key", key), zap.Error(err))
	}
}

func normalizeMediaOwnerID(ownerID string) (uuid.UUID, error) {
	ownerID = strings.ToLower(strings.TrimSpace(ownerID))
	owner, err := uuid.FromString(ownerID)
	if err != nil {
		return uuid.Nil, errors.New("media owner id is invalid")
	}
	return owner, nil
}

func sanitizeMediaFolder(folder string) string {
	folder = strings.Trim(strings.TrimSpace(folder), "/")
	if len(folder) > 128 {
		folder = folder[:128]
	}
	if folder == "" {
		return "misc"
	}

	parts := strings.Split(folder, "/")
	cleaned := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		var builder strings.Builder
		for _, char := range part {
			switch {
			case char >= 'a' && char <= 'z',
				char >= 'A' && char <= 'Z',
				char >= '0' && char <= '9',
				char == '-', char == '_':
				builder.WriteRune(char)
			default:
				builder.WriteRune('-')
			}
		}
		part = strings.Trim(builder.String(), "-")
		if part != "" {
			cleaned = append(cleaned, part)
		}
	}
	if len(cleaned) == 0 {
		return "misc"
	}
	return path.Join(cleaned...)
}
