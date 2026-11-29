package service

import (
	"context"
	"testing"
	"time"

	"github.com/Rizwank123/LahziCart/auth-service/internal/cache"
	"github.com/Rizwank123/LahziCart/auth-service/internal/config"
	"github.com/Rizwank123/LahziCart/auth-service/internal/models"
	"github.com/Rizwank123/LahziCart/auth-service/internal/utils"
	"github.com/gofrs/uuid/v5"
)

type roleAuthRepository struct {
	models.AuthRepository
	user        models.UserAuth
	updatedRole string
}

func (r *roleAuthRepository) GetUserAuthById(context.Context, uuid.UUID) (*models.UserAuth, error) {
	user := r.user
	return &user, nil
}

func (r *roleAuthRepository) UpdateUserRole(_ context.Context, _ uuid.UUID, role string) error {
	r.updatedRole = role
	return nil
}

type roleAuthManager struct {
	utils.AuthManager
	role string
}

func (m *roleAuthManager) GenerateToken(_ string, role string) (*models.LoginResponse, error) {
	m.role = role
	return &models.LoginResponse{
		AccessToken:  "access-token",
		RefreshToken: "refresh-token",
		Jti:          "new-jti",
	}, nil
}

type roleRedisClient struct {
	cache.RedisClient
	deleted map[string]bool
}

func (r *roleRedisClient) Set(context.Context, string, string, time.Duration) error {
	return nil
}

func (r *roleRedisClient) Delete(_ context.Context, key string) error {
	if r.deleted == nil {
		r.deleted = map[string]bool{}
	}
	r.deleted[key] = true
	return nil
}

func TestUpgradeToSellerPersistsRoleAndRevokesOldSession(t *testing.T) {
	repo := &roleAuthRepository{user: models.UserAuth{
		Base:     models.Base{ID: uuid.Must(uuid.NewV4())},
		IsActive: true,
		Role:     models.RoleUser,
	}}
	manager := &roleAuthManager{}
	redis := &roleRedisClient{}
	service := NewAuthServiceImpl(repo, manager, redis, &config.AuthConfig{ExpireIn: 60}, nil)

	_, err := service.UpgradeToSeller(repo.user.ID, "old-jti")
	if err != nil {
		t.Fatalf("UpgradeToSeller() error = %v", err)
	}
	if manager.role != models.RoleSeller {
		t.Fatalf("token role = %q, want %q", manager.role, models.RoleSeller)
	}
	if repo.updatedRole != models.RoleSeller {
		t.Fatalf("stored role = %q, want %q", repo.updatedRole, models.RoleSeller)
	}
	if !redis.deleted["access:old-jti"] || !redis.deleted["refresh:old-jti"] {
		t.Fatal("old session was not revoked")
	}
}

func TestUpgradeToSellerDoesNotDowngradeAdmin(t *testing.T) {
	repo := &roleAuthRepository{user: models.UserAuth{
		Base:     models.Base{ID: uuid.Must(uuid.NewV4())},
		IsActive: true,
		Role:     models.RoleAdmin,
	}}
	manager := &roleAuthManager{}
	service := NewAuthServiceImpl(repo, manager, &roleRedisClient{}, &config.AuthConfig{ExpireIn: 60}, nil)

	_, err := service.UpgradeToSeller(repo.user.ID, "old-jti")
	if err != nil {
		t.Fatalf("UpgradeToSeller() error = %v", err)
	}
	if manager.role != models.RoleAdmin {
		t.Fatalf("token role = %q, want %q", manager.role, models.RoleAdmin)
	}
	if repo.updatedRole != "" {
		t.Fatalf("stored role = %q, want no update", repo.updatedRole)
	}
}
