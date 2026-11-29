package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"testing"
	"time"
)

func TestMinIOUploadPublicReadAndDelete(t *testing.T) {
	endpoint := os.Getenv("MINIO_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("MINIO_TEST_ENDPOINT is not set")
	}

	store, err := NewMinIO(context.Background(), Config{
		Endpoint:      endpoint,
		AccessKey:     envOrDefault("MINIO_TEST_ACCESS_KEY", "minioadmin"),
		SecretKey:     envOrDefault("MINIO_TEST_SECRET_KEY", "minioadmin"),
		Bucket:        envOrDefault("MINIO_TEST_BUCKET", "lahzicart-media-test"),
		PublicBucket:  true,
		MaxUploadSize: 1024 * 1024,
		AutoProvision: true,
	})
	if err != nil {
		t.Fatalf("NewMinIO() error = %v", err)
	}

	key := fmt.Sprintf("integration/%d.jpg", time.Now().UnixNano())
	payload := []byte("image payload")
	object, err := store.Put(context.Background(), key, bytes.NewReader(payload), int64(len(payload)), "image/jpeg")
	if err != nil {
		t.Fatalf("Put() error = %v", err)
	}

	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Get(object.URL)
	if err != nil {
		t.Fatalf("GET public object: %v", err)
	}
	body, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if err != nil {
		t.Fatalf("read public object: %v", err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET public object status = %d, want 200", response.StatusCode)
	}
	if !bytes.Equal(body, payload) {
		t.Fatalf("GET public object body = %q, want %q", body, payload)
	}

	if err := store.Delete(context.Background(), key); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
}

func TestMinIOPrivateBucketRejectsAnonymousRead(t *testing.T) {
	endpoint := os.Getenv("MINIO_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("MINIO_TEST_ENDPOINT is not set")
	}

	bucket := envOrDefault("MINIO_TEST_BUCKET", "lahzicart-media-test") + "-private"
	store, err := NewMinIO(context.Background(), Config{
		Endpoint:      endpoint,
		AccessKey:     envOrDefault("MINIO_TEST_ACCESS_KEY", "minioadmin"),
		SecretKey:     envOrDefault("MINIO_TEST_SECRET_KEY", "minioadmin"),
		Bucket:        bucket,
		PublicBucket:  false,
		MaxUploadSize: 1024 * 1024,
		AutoProvision: true,
	})
	if err != nil {
		t.Fatalf("NewMinIO() error = %v", err)
	}
	defer func() {
		_ = store.client.RemoveBucket(context.Background(), bucket)
	}()

	key := fmt.Sprintf("integration/%d-private.jpg", time.Now().UnixNano())
	payload := []byte("private image payload")
	object, err := store.Put(context.Background(), key, bytes.NewReader(payload), int64(len(payload)), "image/jpeg")
	if err != nil {
		t.Fatalf("Put() error = %v", err)
	}
	defer func() {
		_ = store.Delete(context.Background(), key)
	}()

	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Get(object.URL)
	if err != nil {
		t.Fatalf("GET private object: %v", err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("GET private object status = %d, want 403", response.StatusCode)
	}
}

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
