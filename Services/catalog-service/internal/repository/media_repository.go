package repository

import (
	"context"
	"strings"
	"time"

	"github.com/Rizwank123/LahziCart/catalog-service/internal/models"
	"github.com/gofrs/uuid/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type pgxMediaRepository struct {
	db *pgxpool.Pool
}

func NewMediaRepository(db *pgxpool.Pool) models.MediaRepository {
	return &pgxMediaRepository{db: db}
}

func (r *pgxMediaRepository) SaveMediaObject(ctx context.Context, object *models.MediaObject) error {
	if ctx == nil {
		ctx = context.Background()
	}
	return r.db.QueryRow(ctx, `
		INSERT INTO media_objects (owner_id, object_key, public_url, content_type, size)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at, updated_at`,
		object.OwnerID,
		object.ObjectKey,
		object.PublicURL,
		object.ContentType,
		object.Size,
	).Scan(&object.ID, &object.CreatedAt, &object.UpdatedAt)
}

func (r *pgxMediaRepository) DeleteMediaObject(ctx context.Context, key string, ownerID uuid.UUID) error {
	if ctx == nil {
		ctx = context.Background()
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return models.ErrMediaObjectNotFound
	}

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var object struct {
		ID        uuid.UUID  `db:"id"`
		ObjectKey string     `db:"object_key"`
		DeletedAt *time.Time `db:"deleted_at"`
	}
	if err := tx.QueryRow(ctx, `
		SELECT id, object_key, deleted_at
		FROM media_objects
		WHERE owner_id = $1 AND object_key = $2
		FOR UPDATE`, ownerID, key).Scan(&object.ID, &object.ObjectKey, &object.DeletedAt); err != nil {
		if err == pgx.ErrNoRows {
			return models.ErrMediaObjectNotFound
		}
		return err
	}
	if object.DeletedAt != nil {
		// Deletion is idempotent: a retry after the first committed request
		// succeeds without queueing the object a second time.
		return tx.Commit(ctx)
	}

	var referenced bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM product_images
			WHERE (media_object_id = $1 OR thumbnail_media_object_id = $1)
				AND deleted_at IS NULL
		)`, object.ID).Scan(&referenced); err != nil {
		return err
	}
	if referenced {
		return models.ErrMediaObjectReferenced
	}

	if _, err := tx.Exec(ctx, `
		UPDATE media_objects
		SET deleted_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL`, object.ID); err != nil {
		return err
	}
	if err := queueMediaObjectDeletions(ctx, tx, &object.ObjectKey); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *pgxMediaRepository) QueueMediaObjectDeletion(ctx context.Context, key string) error {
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
