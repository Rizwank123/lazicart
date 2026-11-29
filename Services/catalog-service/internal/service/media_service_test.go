package service

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/Rizwank123/LahziCart/catalog-service/internal/models"
	"github.com/Rizwank123/LahziCart/shared/storage"
	"github.com/gofrs/uuid/v5"
)

type fakeMediaStore struct {
	deleted []string
}

func (s *fakeMediaStore) Put(_ context.Context, key string, _ io.Reader, _ int64, _ string) (storage.Object, error) {
	return storage.Object{Key: key, URL: "http://cdn.example.com/" + key, ContentType: "image/jpeg", Size: 5}, nil
}

func (s *fakeMediaStore) Delete(_ context.Context, key string) error {
	s.deleted = append(s.deleted, key)
	return nil
}

func (s *fakeMediaStore) PublicURL(key string) string {
	return "http://cdn.example.com/" + key
}

type fakeMediaRepository struct {
	saved      []models.MediaObject
	deleted    []string
	queued     []string
	deleteErr  error
	assignedID uuid.UUID
}

func (r *fakeMediaRepository) SaveMediaObject(_ context.Context, object *models.MediaObject) error {
	if r.assignedID == uuid.Nil {
		r.assignedID = uuid.Must(uuid.NewV4())
	}
	object.ID = r.assignedID
	r.saved = append(r.saved, *object)
	return nil
}

func (r *fakeMediaRepository) DeleteMediaObject(_ context.Context, key string, _ uuid.UUID) error {
	if r.deleteErr != nil {
		return r.deleteErr
	}
	r.deleted = append(r.deleted, key)
	return nil
}

func (r *fakeMediaRepository) QueueMediaObjectDeletion(_ context.Context, key string) error {
	r.queued = append(r.queued, key)
	return nil
}

func TestSanitizeMediaFolder(t *testing.T) {
	got := sanitizeMediaFolder(" catalog summer/sale ")
	want := "catalog-summer/sale"
	if got != want {
		t.Fatalf("sanitizeMediaFolder() = %q, want %q", got, want)
	}
	if got := sanitizeMediaFolder("../"); got != "misc" {
		t.Fatalf("sanitizeMediaFolder() = %q, want misc", got)
	}
}

func TestNewObjectKey(t *testing.T) {
	key, err := newObjectKey("products/product-id", "JPG")
	if err != nil {
		t.Fatalf("newObjectKey() error = %v", err)
	}
	if !strings.HasPrefix(key, "products/product-id/") || !strings.HasSuffix(key, ".jpg") {
		t.Fatalf("newObjectKey() = %q", key)
	}
}

func TestMediaServiceUploadUsesOwnerPrefixAndPersistsObject(t *testing.T) {
	ownerID := "11111111-1111-4111-8111-111111111111"
	repo := &fakeMediaRepository{}
	service := NewMediaService(&fakeMediaStore{}, repo)
	uploaded, err := service.UploadImage(context.Background(), models.UploadMediaImageInput{
		OwnerID:     ownerID,
		Folder:      "banners",
		Image:       strings.NewReader("image"),
		ImageSize:   5,
		ContentType: "image/jpeg",
		Extension:   "jpg",
	})
	if err != nil {
		t.Fatalf("UploadImage() error = %v", err)
	}
	if !strings.HasPrefix(uploaded.Key, "media/"+ownerID+"/banners/") {
		t.Fatalf("UploadImage() key = %q", uploaded.Key)
	}
	if uploaded.ID == uuid.Nil {
		t.Fatal("UploadImage() id is empty")
	}
	if len(repo.saved) != 1 || repo.saved[0].ObjectKey != uploaded.Key || repo.saved[0].PublicURL != uploaded.URL {
		t.Fatalf("persisted media objects = %#v", repo.saved)
	}
}

func TestMediaServiceDeleteRejectsAnotherOwner(t *testing.T) {
	ownerID := "11111111-1111-4111-8111-111111111111"
	otherOwnerID := "22222222-2222-4222-8222-222222222222"
	repo := &fakeMediaRepository{}
	service := NewMediaService(&fakeMediaStore{}, repo)
	key := "media/" + ownerID + "/banners/image.jpg"
	if err := service.DeleteImage(context.Background(), key, otherOwnerID); err == nil {
		t.Fatal("DeleteImage() expected an error")
	}
	if len(repo.deleted) != 0 {
		t.Fatalf("deleted objects = %v", repo.deleted)
	}
}

func TestMediaServiceDeleteUsesPersistedOwnerScopedRepository(t *testing.T) {
	ownerID := "11111111-1111-4111-8111-111111111111"
	repo := &fakeMediaRepository{}
	service := NewMediaService(&fakeMediaStore{}, repo)
	key := "media/" + ownerID + "/banners/image.jpg"
	if err := service.DeleteImage(context.Background(), key, ownerID); err != nil {
		t.Fatalf("DeleteImage() error = %v", err)
	}
	if len(repo.deleted) != 1 || repo.deleted[0] != key {
		t.Fatalf("deleted objects = %v", repo.deleted)
	}
}
