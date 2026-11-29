package models

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/gofrs/uuid/v5"
)

var (
	// ErrMediaObjectNotFound is returned when a generic media object does not
	// exist or does not belong to the authenticated owner.
	ErrMediaObjectNotFound = errors.New("media object not found")
	// ErrMediaObjectReferenced is returned when a media object is still used by
	// a product image.
	ErrMediaObjectReferenced = errors.New("media object is referenced")
	// ErrMediaObjectForbidden is returned when a product tries to attach a
	// generic media object owned by another user.
	ErrMediaObjectForbidden = errors.New("media object belongs to another user")
	// ErrInvalidMediaObject is returned for an invalid media object locator.
	ErrInvalidMediaObject = errors.New("invalid media object key")
)

type UploadMediaImageInput struct {
	OwnerID     string
	Folder      string
	Image       io.Reader
	ImageSize   int64
	ContentType string
	Extension   string
}

type MediaImage struct {
	ID          uuid.UUID `json:"id"`
	Key         string    `json:"key"`
	URL         string    `json:"url"`
	ContentType string    `json:"content_type"`
	Size        int64     `json:"size"`
}

// MediaObject is the server-side registry entry for a reusable media object.
// The object key and public URL are persisted so deletion never has to trust a
// client-supplied URL or reconstruct an object key from request data.
type MediaObject struct {
	ID          uuid.UUID  `json:"id"`
	OwnerID     uuid.UUID  `json:"owner_id"`
	ObjectKey   string     `json:"key"`
	PublicURL   string     `json:"url"`
	ContentType string     `json:"content_type"`
	Size        int64      `json:"size"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	DeletedAt   *time.Time `json:"deleted_at,omitempty"`
}

type MediaService interface {
	UploadImage(ctx context.Context, in UploadMediaImageInput) (MediaImage, error)
	DeleteImage(ctx context.Context, key, ownerID string) error
}

// MediaRepository persists reusable media ownership and coordinates safe
// deletion with product-image references.
type MediaRepository interface {
	SaveMediaObject(ctx context.Context, object *MediaObject) error
	DeleteMediaObject(ctx context.Context, key string, ownerID uuid.UUID) error
	QueueMediaObjectDeletion(ctx context.Context, key string) error
}

type MediaObjectDeletion struct {
	ID        uuid.UUID `db:"id"`
	ObjectKey string    `db:"object_key"`
	Attempts  int       `db:"attempts"`
}

type MediaCleanupRepository interface {
	ClaimMediaObjectDeletions(ctx context.Context, limit int, lease time.Duration) ([]MediaObjectDeletion, error)
	CompleteMediaObjectDeletion(ctx context.Context, id uuid.UUID) error
	FailMediaObjectDeletion(ctx context.Context, id uuid.UUID, message string, nextAttempt time.Time) error
	QueueMediaObjectDeletion(ctx context.Context, key string) error
}
