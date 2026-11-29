package handler

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
)

func TestBindUploadedImageRejectsOversizedBody(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "large.png")
	if err != nil {
		t.Fatalf("CreateFormFile() error = %v", err)
	}
	if _, err := part.Write(bytes.Repeat([]byte{0}, 2<<20)); err != nil {
		t.Fatalf("write multipart file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/upload", &body)
	req.Header.Set(echo.HeaderContentType, writer.FormDataContentType())
	ctx := echo.New().NewContext(req, httptest.NewRecorder())
	limitUploadBody(ctx, 10)

	_, err = bindUploadedImage(ctx, "file", 10)
	if !isUploadTooLarge(err) {
		t.Fatalf("bindUploadedImage() error = %v, want upload-too-large error", err)
	}
}

func TestDetectImageContentType(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want string
	}{
		{name: "PNG", data: []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, want: "image/png"},
		{name: "AVIF", data: []byte{0, 0, 0, 32, 'f', 't', 'y', 'p', 'a', 'v', 'i', 'f'}, want: "image/avif"},
		{name: "unsupported", data: []byte("plain text"), want: "text/plain; charset=utf-8"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := detectImageContentType(test.data); got != test.want {
				t.Fatalf("detectImageContentType() = %q, want %q", got, test.want)
			}
		})
	}
}
