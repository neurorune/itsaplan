package storage_test

import (
	"testing"

	"github.com/neurorune/itsaplan/internal/storage"
)

var (
	_ storage.BlobStore = (*storage.Local)(nil)
	_ storage.BlobStore = (*storage.S3)(nil)
)

// TestS3RejectsUnsafeKeysBeforeRequest relies on key validation happening
// before any HTTP request, so a zero-value client must still return errors.
func TestS3RejectsUnsafeKeysBeforeRequest(t *testing.T) {
	s := &storage.S3{}
	for _, key := range unsafeStorageKeys {
		if _, _, err := s.Open(key); err == nil {
			t.Errorf("S3.Open(%q) succeeded, want error", key)
		}
		if err := s.Delete(key); err == nil {
			t.Errorf("S3.Delete(%q) succeeded, want error", key)
		}
		if _, err := s.Size(key); err == nil {
			t.Errorf("S3.Size(%q) succeeded, want error", key)
		}
	}
}

func TestNewS3ConfigurationValidation(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "")
	t.Setenv("AWS_SESSION_TOKEN", "")

	tests := []struct {
		name      string
		endpoint  string
		bucket    string
		region    string
		access    string
		secret    string
		forcePath bool
		wantErr   bool
	}{
		{"missing endpoint", "", "bucket", "", "ak", "sk", true, true},
		{"missing bucket", "https://s3.example.com", "", "", "ak", "sk", true, true},
		{"unsupported scheme", "ftp://s3.example.com", "bucket", "", "ak", "sk", true, true},
		{"invalid endpoint", "://bad", "bucket", "", "ak", "sk", true, true},
		{"secret without access key", "https://s3.example.com", "bucket", "", "", "sk", true, true},
		{"access key without secret", "https://s3.example.com", "bucket", "", "ak", "", true, true},
		{"valid with default region", "https://s3.example.com", "bucket", "", "ak", "sk", true, false},
		{"valid with explicit region", "https://s3.example.com", "bucket", "eu-west-1", "ak", "sk", false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s, err := storage.NewS3(tc.endpoint, tc.bucket, tc.region, tc.access, tc.secret, "", tc.forcePath)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("NewS3(...) = %+v, want error", s)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewS3: %v", err)
			}
			if s.ForcePathStyle != tc.forcePath {
				t.Fatalf("ForcePathStyle = %v, want %v", s.ForcePathStyle, tc.forcePath)
			}
			wantRegion := tc.region
			if wantRegion == "" {
				wantRegion = "us-east-1"
			}
			if s.Region != wantRegion {
				t.Fatalf("Region = %q, want %q", s.Region, wantRegion)
			}
		})
	}
}
