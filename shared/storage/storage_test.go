package storage

import "testing"

func TestBuildPublicURL(t *testing.T) {
	tests := []struct {
		name      string
		publicURL string
		endpoint  string
		bucket    string
		useSSL    bool
		want      string
	}{
		{
			name:     "derived local URL",
			endpoint: "localhost:9000",
			bucket:   "lahzicart-media",
			want:     "http://localhost:9000/lahzicart-media",
		},
		{
			name:     "derived secure URL",
			endpoint: "storage.example.com",
			bucket:   "media",
			useSSL:   true,
			want:     "https://storage.example.com/media",
		},
		{
			name:      "CDN bucket URL",
			publicURL: "https://cdn.example.com/media",
			endpoint:  "localhost:9000",
			bucket:    "lahzicart-media",
			want:      "https://cdn.example.com/media",
		},
		{
			name:      "origin URL receives bucket",
			publicURL: "https://cdn.example.com",
			endpoint:  "localhost:9000",
			bucket:    "lahzicart-media",
			want:      "https://cdn.example.com/lahzicart-media",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := buildPublicURL(test.publicURL, test.endpoint, test.bucket, test.useSSL)
			if err != nil {
				t.Fatalf("buildPublicURL() error = %v", err)
			}
			if got != test.want {
				t.Fatalf("buildPublicURL() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestValidateKey(t *testing.T) {
	for _, key := range []string{"media/category/image.jpg", "products/id/image.webp"} {
		if err := validateKey(key); err != nil {
			t.Fatalf("validateKey(%q) error = %v", key, err)
		}
	}
	for _, key := range []string{"", "/media/image.jpg", "media//image.jpg", "media/../image.jpg"} {
		if err := validateKey(key); err == nil {
			t.Fatalf("validateKey(%q) expected an error", key)
		}
	}
}

func TestEncodeObjectKey(t *testing.T) {
	got := encodeObjectKey("media/catalog summer/image name.jpg")
	want := "media/catalog%20summer/image%20name.jpg"
	if got != want {
		t.Fatalf("encodeObjectKey() = %q, want %q", got, want)
	}
}
