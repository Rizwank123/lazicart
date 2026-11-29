package service

import (
	"context"
	"errors"
	"time"

	"github.com/Rizwank123/LahziCart/catalog-service/internal/models"
	"github.com/Rizwank123/LahziCart/shared/storage"
	"go.uber.org/zap"
)

type MediaCleanupService struct {
	repo     models.MediaCleanupRepository
	store    storage.Store
	logger   *zap.Logger
	interval time.Duration
	batch    int
}

func NewMediaCleanupService(repo models.MediaCleanupRepository, store storage.Store, logger *zap.Logger) *MediaCleanupService {
	return &MediaCleanupService{
		repo:     repo,
		store:    store,
		logger:   logger,
		interval: 30 * time.Second,
		batch:    100,
	}
}

func (s *MediaCleanupService) Run(ctx context.Context) {
	s.cleanup(ctx)
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.cleanup(ctx)
		}
	}
}

func (s *MediaCleanupService) cleanup(ctx context.Context) {
	if err := s.CleanupOnce(ctx); err != nil {
		s.logger.Error("media object cleanup failed", zap.Error(err))
	}
}

func (s *MediaCleanupService) CleanupOnce(ctx context.Context) error {
	if s.repo == nil {
		return errors.New("media cleanup repository is not configured")
	}
	if s.store == nil {
		return errors.New("object storage is not configured")
	}

	jobs, err := s.repo.ClaimMediaObjectDeletions(ctx, s.batch, 5*time.Minute)
	if err != nil {
		return err
	}
	var firstErr error
	for _, job := range jobs {
		if err := s.store.Delete(ctx, job.ObjectKey); err != nil {
			nextAttempt := time.Now().Add(cleanupRetryDelay(job.Attempts))
			if failErr := s.repo.FailMediaObjectDeletion(ctx, job.ID, err.Error(), nextAttempt); failErr != nil && firstErr == nil {
				firstErr = failErr
			}
			s.logger.Error("failed to delete media object", zap.String("key", job.ObjectKey), zap.Error(err))
			continue
		}
		if err := s.repo.CompleteMediaObjectDeletion(ctx, job.ID); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			s.logger.Error("failed to complete media object deletion", zap.String("key", job.ObjectKey), zap.Error(err))
		}
	}
	return firstErr
}

func cleanupRetryDelay(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	delay := time.Second
	for i := 1; i < attempts; i++ {
		delay *= 2
		if delay >= time.Hour {
			return time.Hour
		}
	}
	return delay
}
