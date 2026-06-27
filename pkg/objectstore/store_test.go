package objectstore

import (
	"context"
	"testing"
)

func TestGetConfigFromEnv(t *testing.T) {
	t.Setenv("TEST_ENDPOINT", "minio.example.com:9000")
	t.Setenv("TEST_REGION", "eu-west-1")
	t.Setenv("TEST_BUCKET", "test-bucket")
	t.Setenv("TEST_ACCESS_KEY", "access123")
	t.Setenv("TEST_SECRET_KEY", "secret456")
	t.Setenv("TEST_USE_SSL", "true")
	t.Setenv("TEST_PUBLIC_BASE_URL", "https://cdn.example.com/wiki-media")

	cfg, err := GetConfigFromEnv("TEST")
	if err != nil {
		t.Fatalf("GetConfigFromEnv error: %v", err)
	}

	if cfg.Endpoint != "minio.example.com:9000" {
		t.Errorf("Endpoint = %q, want %q", cfg.Endpoint, "minio.example.com:9000")
	}

	if cfg.Region != "eu-west-1" {
		t.Errorf("Region = %q, want %q", cfg.Region, "eu-west-1")
	}

	if cfg.Bucket != "test-bucket" {
		t.Errorf("Bucket = %q, want %q", cfg.Bucket, "test-bucket")
	}

	if cfg.AccessKey != "access123" {
		t.Errorf("AccessKey = %q, want %q", cfg.AccessKey, "access123")
	}

	if cfg.SecretKey != "secret456" {
		t.Errorf("SecretKey = %q, want %q", cfg.SecretKey, "secret456")
	}

	if !cfg.UseSSL {
		t.Error("UseSSL = false, want true")
	}

	if cfg.PublicBaseURL != "https://cdn.example.com/wiki-media" {
		t.Errorf("PublicBaseURL = %q, want %q", cfg.PublicBaseURL, "https://cdn.example.com/wiki-media")
	}
}

func TestGetConfigFromEnvDefaults(t *testing.T) {
	cfg, err := GetConfigFromEnv("NONEXISTENT_PREFIX")
	if err != nil {
		t.Fatalf("GetConfigFromEnv error: %v", err)
	}

	if cfg.Endpoint != "localhost:9000" {
		t.Errorf("default Endpoint = %q, want %q", cfg.Endpoint, "localhost:9000")
	}

	if cfg.Region != "us-east-1" {
		t.Errorf("default Region = %q, want %q", cfg.Region, "us-east-1")
	}

	if cfg.Bucket != "wiki-media" {
		t.Errorf("default Bucket = %q, want %q", cfg.Bucket, "wiki-media")
	}

	if cfg.AccessKey != "" {
		t.Errorf("default AccessKey = %q, want empty", cfg.AccessKey)
	}

	if cfg.SecretKey != "" {
		t.Errorf("default SecretKey = %q, want empty", cfg.SecretKey)
	}

	if cfg.UseSSL {
		t.Error("default UseSSL should be false")
	}
}

func TestNewRejectsMissingCredentials(t *testing.T) {
	cases := []struct {
		name string
		cfg  *Config
	}{
		{
			name: "missing access key",
			cfg: &Config{
				Endpoint:  "localhost:9000",
				Region:    "us-east-1",
				Bucket:    "wiki-media",
				SecretKey: "secret",
			},
		},
		{
			name: "missing secret key",
			cfg: &Config{
				Endpoint:  "localhost:9000",
				Region:    "us-east-1",
				Bucket:    "wiki-media",
				AccessKey: "access",
			},
		},
	}

	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			_, err := New(context.Background(), testCase.cfg)
			if err == nil {
				t.Fatal("New() error = nil, want credential validation error")
			}
		})
	}
}

func TestStoreURLUsesPublicBaseURL(t *testing.T) {
	s := &Store{
		bucket:        "wiki-media",
		useSSL:        false,
		publicBaseURL: "https://cdn.example.com/assets",
	}

	got := s.URL("/media/page-1/photo.png")
	want := "https://cdn.example.com/assets/media/page-1/photo.png"
	if got != want {
		t.Fatalf("URL() = %q, want %q", got, want)
	}
}

func TestStoreURLFallsBackToEndpointAndBucket(t *testing.T) {
	s := &Store{
		bucket:       "wiki-media",
		useSSL:       true,
		endpointHost: "minio.internal:9000",
	}

	got := s.URL("media/page-1/photo.webp")
	want := "https://minio.internal:9000/wiki-media/media/page-1/photo.webp"
	if got != want {
		t.Fatalf("URL() = %q, want %q", got, want)
	}
}

func TestStoreKeyFromURLUsesPublicBaseURL(t *testing.T) {
	s := &Store{
		bucket:        "wiki-media",
		publicBaseURL: "https://cdn.example.com/assets",
	}

	got := s.KeyFromURL("https://cdn.example.com/assets/media/page-1/photo.png")
	want := "media/page-1/photo.png"
	if got != want {
		t.Fatalf("KeyFromURL() = %q, want %q", got, want)
	}
}

func TestStoreKeyFromURLFallsBackToBucketURL(t *testing.T) {
	s := &Store{
		bucket: "wiki-media",
	}

	got := s.KeyFromURL("https://minio.internal:9000/wiki-media/media/page-1/photo.png")
	want := "media/page-1/photo.png"
	if got != want {
		t.Fatalf("KeyFromURL() = %q, want %q", got, want)
	}
}
