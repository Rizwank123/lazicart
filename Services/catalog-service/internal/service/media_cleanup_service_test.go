package service

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/Rizwank123/LahziCart/catalog-service/internal/models"
	"github.com/Rizwank123/LahziCart/shared/storage"
	"github.com/gofrs/uuid/v5"
	"go.uber.org/zap"
)

type fakeCleanupRepository struct {
	jobs       []models.MediaObjectDeletion
	completed  []uuid.UUID
	failed     []uuid.UUID
	nextRetry  []time.Time
	failRemove bool
}

func (r *fakeCleanupRepository) ClaimMediaObjectDeletions(_ context.Context, _ int, _ time.Duration) ([]models.MediaObjectDeletion, error) {
	return r.jobs, nil
}

func (r *fakeCleanupRepository) CompleteMediaObjectDeletion(_ context.Context, id uuid.UUID) error {
	if r.failRemove {
		return errors.New("complete failed")
	}
	r.completed = append(r.completed, id)
	return nil
}

func (r *fakeCleanupRepository) FailMediaObjectDeletion(_ context.Context, id uuid.UUID, _ string, nextAttempt time.Time) error {
	r.failed = append(r.failed, id)
	r.nextRetry = append(r.nextRetry, nextAttempt)
	return nil
}

func (r *fakeCleanupRepository) QueueMediaObjectDeletion(context.Context, string) error {
	return nil
}

type fakeCleanupStore struct {
	deleteErr error
	deleted   []string
}

func (s *fakeCleanupStore) Put(_ context.Context, key string, _ io.Reader, _ int64, _ string) (storage.Object, error) {
	return storage.Object{Key: key}, nil
}

func (s *fakeCleanupStore) Delete(_ context.Context, key string) error {
	s.deleted = append(s.deleted, key)
	return s.deleteErr
}

func (s *fakeCleanupStore) PublicURL(key string) string {
	return key
}

func TestMediaCleanupServiceDeletesQueuedObjects(t *testing.T) {
	jobID := uuid.Must(uuid.NewV4())
	repo := &fakeCleanupRepository{jobs: []models.MediaObjectDeletion{{ID: jobID, ObjectKey: "media/old.jpg", Attempts: 1}}}
	store := &fakeCleanupStore{}
	cleanup := NewMediaCleanupService(repo, store, zap.NewNop())

	if err := cleanup.CleanupOnce(context.Background()); err != nil {
		t.Fatalf("CleanupOnce() error = %v", err)
	}
	if len(store.deleted) != 1 || store.deleted[0] != "media/old.jpg" {
		t.Fatalf("deleted objects = %v", store.deleted)
	}
	if len(repo.completed) != 1 || repo.completed[0] != jobID {
		t.Fatalf("completed jobs = %v", repo.completed)
	}
}

func TestMediaCleanupServiceRetainsFailedObjects(t *testing.T) {
	jobID := uuid.Must(uuid.NewV4())
	repo := &fakeCleanupRepository{jobs: []models.MediaObjectDeletion{{ID: jobID, ObjectKey: "media/old.jpg", Attempts: 2}}}
	store := &fakeCleanupStore{deleteErr: errors.New("storage unavailable")}
	cleanup := NewMediaCleanupService(repo, store, zap.NewNop())

	if err := cleanup.CleanupOnce(context.Background()); err != nil {
		t.Fatalf("CleanupOnce() error = %v", err)
	}
	if len(repo.failed) != 1 || repo.failed[0] != jobID {
		t.Fatalf("failed jobs = %v", repo.failed)
	}
	if len(repo.completed) != 0 {
		t.Fatalf("completed jobs = %v", repo.completed)
	}
	if len(repo.nextRetry) != 1 {
		t.Fatalf("next retry times = %v", repo.nextRetry)
	}
}

func TestCleanupRetryDelayIsBounded(t *testing.T) {
	if got := cleanupRetryDelay(1); got != time.Second {
		t.Fatalf("cleanupRetryDelay(1) = %v, want %v", got, time.Second)
	}
	if got := cleanupRetryDelay(3); got != 4*time.Second {
		t.Fatalf("cleanupRetryDelay(3) = %v, want %v", got, 4*time.Second)
	}
	if got := cleanupRetryDelay(100); got != time.Hour {
		t.Fatalf("cleanupRetryDelay(100) = %v, want %v", got, time.Hour)
	}
}
