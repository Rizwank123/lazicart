package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

const (
	DefaultBucket        = "lahzicart-media"
	DefaultMaxUploadSize = int64(10 << 20)
)

var (
	ErrInvalidKey      = errors.New("invalid object key")
	ErrObjectTooLarge  = errors.New("object exceeds the maximum upload size")
	ErrMissingEndpoint = errors.New("object storage endpoint is required")
)

type Config struct {
	Endpoint      string
	AccessKey     string
	SecretKey     string
	Bucket        string
	Region        string
	PublicURL     string
	UseSSL        bool
	PublicBucket  bool
	MaxUploadSize int64
	// AutoProvision allows the application to create the bucket and replace
	// its anonymous-read policy. Production deployments should provision the
	// bucket separately and leave this disabled so the application only needs
	// object permissions.
	AutoProvision bool
}

type Object struct {
	Key         string `json:"key"`
	URL         string `json:"url"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
}

type Store interface {
	Put(ctx context.Context, key string, reader io.Reader, size int64, contentType string) (Object, error)
	Delete(ctx context.Context, key string) error
	PublicURL(key string) string
}

type MinIO struct {
	client        *minio.Client
	bucket        string
	publicURL     string
	maxUploadSize int64
}

func NewMinIO(ctx context.Context, cfg Config) (*MinIO, error) {
	endpoint, useSSL, err := normalizeEndpoint(cfg.Endpoint, cfg.UseSSL)
	if err != nil {
		return nil, err
	}
	if cfg.AccessKey == "" || cfg.SecretKey == "" {
		return nil, errors.New("object storage access key and secret key are required")
	}

	bucket := strings.TrimSpace(cfg.Bucket)
	if bucket == "" {
		bucket = DefaultBucket
	}
	if strings.Contains(bucket, "/") {
		return nil, errors.New("object storage bucket is invalid")
	}

	maxUploadSize := cfg.MaxUploadSize
	if maxUploadSize <= 0 {
		maxUploadSize = DefaultMaxUploadSize
	}

	publicURL, err := buildPublicURL(cfg.PublicURL, endpoint, bucket, useSSL)
	if err != nil {
		return nil, err
	}

	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: useSSL,
		Region: cfg.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("create object storage client: %w", err)
	}

	store := &MinIO{
		client:        client,
		bucket:        bucket,
		publicURL:     publicURL,
		maxUploadSize: maxUploadSize,
	}
	if cfg.AutoProvision {
		if err := store.ensureBucket(ctx, cfg.PublicBucket, cfg.Region); err != nil {
			return nil, err
		}
	}
	return store, nil
}

func (s *MinIO) Put(ctx context.Context, key string, reader io.Reader, size int64, contentType string) (Object, error) {
	if err := validateKey(key); err != nil {
		return Object{}, err
	}
	if reader == nil {
		return Object{}, errors.New("object reader is required")
	}
	if size < 0 {
		return Object{}, errors.New("object size is required")
	}
	if size > s.maxUploadSize {
		return Object{}, fmt.Errorf("%w: maximum is %d bytes", ErrObjectTooLarge, s.maxUploadSize)
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	_, err := s.client.PutObject(ctx, s.bucket, key, reader, size, minio.PutObjectOptions{
		ContentType:  contentType,
		CacheControl: "public, max-age=31536000, immutable",
	})
	if err != nil {
		return Object{}, fmt.Errorf("upload object %q: %w", key, err)
	}

	return Object{
		Key:         key,
		URL:         s.PublicURL(key),
		ContentType: contentType,
		Size:        size,
	}, nil
}

func (s *MinIO) Delete(ctx context.Context, key string) error {
	if key == "" {
		return nil
	}
	if err := validateKey(key); err != nil {
		return err
	}
	if err := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			return nil
		}
		return fmt.Errorf("delete object %q: %w", key, err)
	}
	return nil
}

func (s *MinIO) PublicURL(key string) string {
	if validateKey(key) != nil {
		return ""
	}
	return s.publicURL + "/" + encodeObjectKey(key)
}

func (s *MinIO) ensureBucket(ctx context.Context, public bool, region string) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return fmt.Errorf("check object storage bucket: %w", err)
	}
	if !exists {
		if err := s.client.MakeBucket(ctx, s.bucket, minio.MakeBucketOptions{Region: region}); err != nil {
			return fmt.Errorf("create object storage bucket: %w", err)
		}
	}
	if !public {
		if err := s.client.SetBucketPolicy(ctx, s.bucket, ""); err != nil && minio.ToErrorResponse(err).Code != "NoSuchBucketPolicy" {
			return fmt.Errorf("remove public object storage policy: %w", err)
		}
		return nil
	}

	policy, err := json.Marshal(map[string]any{
		"Version": "2012-10-17",
		"Statement": []map[string]any{
			{
				"Effect":    "Allow",
				"Principal": map[string]any{"AWS": []string{"*"}},
				"Action":    []string{"s3:GetObject"},
				"Resource":  []string{"arn:aws:s3:::" + s.bucket + "/*"},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("build object storage policy: %w", err)
	}
	if err := s.client.SetBucketPolicy(ctx, s.bucket, string(policy)); err != nil {
		return fmt.Errorf("set public object storage policy: %w", err)
	}
	return nil
}

func normalizeEndpoint(endpoint string, useSSL bool) (string, bool, error) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return "", false, ErrMissingEndpoint
	}
	if strings.Contains(endpoint, "://") {
		parsed, err := url.Parse(endpoint)
		if err != nil || parsed.Host == "" {
			return "", false, fmt.Errorf("invalid object storage endpoint %q", endpoint)
		}
		if (parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
			return "", false, fmt.Errorf("object storage endpoint must not contain a path, query, or fragment")
		}
		endpoint = parsed.Host
		useSSL = parsed.Scheme == "https"
	}
	if strings.Contains(endpoint, "/") {
		return "", false, fmt.Errorf("invalid object storage endpoint %q", endpoint)
	}
	return endpoint, useSSL, nil
}

func buildPublicURL(publicURL, endpoint, bucket string, useSSL bool) (string, error) {
	publicURL = strings.TrimSpace(publicURL)
	if publicURL == "" {
		scheme := "http"
		if useSSL {
			scheme = "https"
		}
		publicURL = fmt.Sprintf("%s://%s/%s", scheme, endpoint, bucket)
	}
	if !strings.Contains(publicURL, "://") {
		publicURL = "http://" + publicURL
	}

	parsed, err := url.Parse(publicURL)
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("invalid public object storage URL %q", publicURL)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("invalid public object storage URL %q", publicURL)
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	if parsed.Path == "" {
		parsed.Path = "/" + bucket
	}
	return strings.TrimRight(parsed.String(), "/"), nil
}

func validateKey(key string) error {
	if key == "" || strings.HasPrefix(key, "/") || strings.Contains(key, "//") {
		return fmt.Errorf("%w: %q", ErrInvalidKey, key)
	}
	for _, segment := range strings.Split(key, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return fmt.Errorf("%w: %q", ErrInvalidKey, key)
		}
	}
	return nil
}

func encodeObjectKey(key string) string {
	parts := strings.Split(key, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}
