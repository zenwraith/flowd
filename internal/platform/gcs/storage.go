// Package gcs is the Cloud Storage adapter for the MediaUploader port. The
// bucket is configured public-read so Meta can fetch catalogue images by URL
// (PRD architecture §7).
package gcs

import (
	"context"
	"fmt"
	"io"
	"path"

	"cloud.google.com/go/storage"
	"github.com/google/uuid"

	"github.com/zenwraith/flowd/internal/ports"
)

// Uploader uploads media to a Cloud Storage bucket.
type Uploader struct {
	cli    *storage.Client
	bucket string
}

var _ ports.MediaUploader = (*Uploader)(nil)

func New(cli *storage.Client, bucket string) *Uploader {
	return &Uploader{cli: cli, bucket: bucket}
}

// Upload writes the body to tenants/{tenantID}/media/{uuid}{ext} and returns
// the public URL. The bucket itself must be configured with public-read
// permissions (gsutil iam ch allUsers:objectViewer gs://<bucket>).
func (u *Uploader) Upload(ctx context.Context, tenantID, filename, contentType string, body io.Reader) (string, error) {
	if u.bucket == "" {
		return "", fmt.Errorf("gcs: bucket not configured")
	}
	id := uuid.NewString()
	object := fmt.Sprintf("tenants/%s/media/%s%s", tenantID, id, path.Ext(filename))

	w := u.cli.Bucket(u.bucket).Object(object).NewWriter(ctx)
	w.ContentType = contentType
	w.CacheControl = "public, max-age=86400"

	if _, err := io.Copy(w, body); err != nil {
		_ = w.Close()
		return "", fmt.Errorf("gcs: copy: %w", err)
	}
	if err := w.Close(); err != nil {
		return "", fmt.Errorf("gcs: close: %w", err)
	}
	return fmt.Sprintf("https://storage.googleapis.com/%s/%s", u.bucket, object), nil
}
