package handler

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
)

var errImageTooLarge = errors.New("image exceeds the maximum upload size")

type uploadedImage struct {
	Source      multipart.File
	Reader      io.Reader
	Size        int64
	ContentType string
	Extension   string
}

var imageExtensions = map[string]string{
	"image/jpeg": "jpg",
	"image/png":  "png",
	"image/webp": "webp",
	"image/gif":  "gif",
	"image/avif": "avif",
}

func multipartFileHeader(c echo.Context, field string) (*multipart.FileHeader, error) {
	if c.Request().MultipartForm == nil {
		if err := c.Request().ParseMultipartForm(1 << 20); err != nil {
			var maxBytesError *http.MaxBytesError
			if errors.As(err, &maxBytesError) {
				return nil, errImageTooLarge
			}
			return nil, errors.New("image file is required")
		}
	}
	if c.Request().MultipartForm == nil {
		return nil, errors.New("image file is required")
	}
	files := c.Request().MultipartForm.File[field]
	if len(files) == 0 {
		return nil, errors.New("image file is required")
	}
	return files[0], nil
}

func bindUploadedImage(c echo.Context, field string, maxSize int64) (*uploadedImage, error) {
	fileHeader, err := multipartFileHeader(c, field)
	if err != nil {
		return nil, err
	}
	if maxSize <= 0 {
		maxSize = 10 << 20
	}
	if fileHeader.Size > maxSize {
		return nil, errImageTooLarge
	}

	file, err := fileHeader.Open()
	if err != nil {
		return nil, errors.New("could not read image file")
	}
	head, err := io.ReadAll(io.LimitReader(file, 512))
	if err != nil || len(head) == 0 {
		_ = file.Close()
		return nil, errors.New("image file is empty or invalid")
	}

	contentType := detectImageContentType(head)
	extension, ok := imageExtensions[contentType]
	if !ok {
		_ = file.Close()
		return nil, errors.New("only JPEG, PNG, WebP, GIF, and AVIF images are supported")
	}

	return &uploadedImage{
		Source:      file,
		Reader:      io.MultiReader(bytes.NewReader(head), file),
		Size:        fileHeader.Size,
		ContentType: contentType,
		Extension:   extension,
	}, nil
}

func bindOptionalUploadedImage(c echo.Context, field string, maxSize int64) (*uploadedImage, error) {
	if c.Request().MultipartForm == nil {
		return nil, nil
	}
	files := c.Request().MultipartForm.File[field]
	if len(files) == 0 {
		return nil, nil
	}
	return bindUploadedImage(c, field, maxSize)
}

func detectImageContentType(head []byte) string {
	contentType := http.DetectContentType(head)
	if contentType != "application/octet-stream" || len(head) < 12 {
		return contentType
	}
	if string(head[4:8]) != "ftyp" {
		return contentType
	}
	brand := string(head[8:12])
	if brand == "avif" || brand == "avis" {
		return "image/avif"
	}
	return contentType
}

func cleanupMultipartFiles(c echo.Context) {
	if c.Request().MultipartForm != nil {
		_ = c.Request().MultipartForm.RemoveAll()
	}
}

func limitUploadBody(c echo.Context, maxSize int64) {
	if maxSize <= 0 {
		maxSize = 10 << 20
	}
	limit := maxSize*2 + (1 << 20)
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, limit)
}

func isUploadTooLarge(err error) bool {
	return errors.Is(err, errImageTooLarge) || strings.Contains(strings.ToLower(err.Error()), "request body too large")
}
