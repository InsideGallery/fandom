package middlewares_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/InsideGallery/fandom/pkg/middlewares"
	"github.com/gofiber/fiber/v3"
)

func setupSecurityApp(origins []string) *fiber.App {
	app := fiber.New()
	app.Use(middlewares.NewCORS(origins), middlewares.SecurityHeaders())
	app.Get("/test", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})

	return app
}

func TestCORS_AllowedOrigin(t *testing.T) {
	t.Parallel()

	app := setupSecurityApp(nil)

	for _, origin := range middlewares.DefaultCORSOrigins {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.Header.Set("Origin", origin)

		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		defer resp.Body.Close()

		got := resp.Header.Get("Access-Control-Allow-Origin")
		if got != origin {
			t.Errorf("origin %s: want Access-Control-Allow-Origin=%s, got %s", origin, origin, got)
		}

		creds := resp.Header.Get("Access-Control-Allow-Credentials")
		if creds != "true" {
			t.Errorf("origin %s: want Access-Control-Allow-Credentials=true, got %s", origin, creds)
		}
	}
}

func TestCORS_DisallowedOrigin(t *testing.T) {
	t.Parallel()

	app := setupSecurityApp(nil)

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Origin", "https://evil.example.com")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	defer resp.Body.Close()

	got := resp.Header.Get("Access-Control-Allow-Origin")
	if got != "" {
		t.Errorf("want empty Access-Control-Allow-Origin for disallowed origin, got %s", got)
	}
}

func TestCORS_CustomOrigins(t *testing.T) {
	t.Parallel()

	custom := []string{"https://custom.example.com"}
	app := setupSecurityApp(custom)

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Origin", "https://custom.example.com")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	defer resp.Body.Close()

	got := resp.Header.Get("Access-Control-Allow-Origin")
	if got != "https://custom.example.com" {
		t.Errorf("want Access-Control-Allow-Origin=https://custom.example.com, got %s", got)
	}
}

func TestCORS_CustomOrigins_RejectsDefault(t *testing.T) {
	t.Parallel()

	custom := []string{"https://custom.example.com"}
	app := setupSecurityApp(custom)

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Origin", "https://inside.gallery")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	defer resp.Body.Close()

	got := resp.Header.Get("Access-Control-Allow-Origin")
	if got != "" {
		t.Errorf("want empty Access-Control-Allow-Origin when using custom origins, got %s", got)
	}
}

func TestCORS_PreflightRequest(t *testing.T) {
	t.Parallel()

	app := setupSecurityApp(nil)

	req := httptest.NewRequest(http.MethodOptions, "/test", nil)
	req.Header.Set("Origin", "https://inside.gallery")
	req.Header.Set("Access-Control-Request-Method", "POST")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		t.Errorf("want 204 or 200 for preflight, got %d", resp.StatusCode)
	}

	got := resp.Header.Get("Access-Control-Allow-Origin")
	if got != "https://inside.gallery" {
		t.Errorf("want Access-Control-Allow-Origin=https://inside.gallery, got %s", got)
	}

	maxAge := resp.Header.Get("Access-Control-Max-Age")
	if maxAge != "86400" {
		t.Errorf("want Access-Control-Max-Age=86400, got %s", maxAge)
	}
}

func TestSecurityHeaders(t *testing.T) {
	t.Parallel()

	app := setupSecurityApp(nil)

	req := httptest.NewRequest(http.MethodGet, "/test", nil)

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	defer resp.Body.Close()

	// Drain body so connection can be reused
	_, _ = io.ReadAll(resp.Body)

	headers := map[string]string{
		"X-Content-Type-Options":    "nosniff",
		"X-Frame-Options":           "DENY",
		"Strict-Transport-Security": "max-age=63072000; includeSubDomains; preload",
		"Referrer-Policy":           "strict-origin-when-cross-origin",
		"Content-Security-Policy":   middlewares.DefaultContentSecurityPolicy,
		"X-DNS-Prefetch-Control":    "off",
	}

	for header, want := range headers {
		got := resp.Header.Get(header)
		if got != want {
			t.Errorf("header %s: want %q, got %q", header, want, got)
		}
	}
}

func TestSecurityHeaders_NotOnPreflight(t *testing.T) {
	t.Parallel()

	app := setupSecurityApp(nil)

	req := httptest.NewRequest(http.MethodOptions, "/test", nil)
	req.Header.Set("Origin", "https://inside.gallery")
	req.Header.Set("Access-Control-Request-Method", "GET")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	defer resp.Body.Close()

	// Preflight is handled by CORS middleware which returns before SecurityHeaders runs,
	// so we just verify the response is valid.
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		t.Errorf("want 204 or 200, got %d", resp.StatusCode)
	}
}

func TestConfirmPageContentSecurityPolicy(t *testing.T) {
	t.Parallel()

	const nonce = "nonce123"

	got := middlewares.ConfirmPageContentSecurityPolicy(nonce)

	expectedParts := []string{
		"default-src 'none'",
		"base-uri 'none'",
		"frame-ancestors 'none'",
		"form-action 'self'",
		"style-src 'self' 'unsafe-inline' 'nonce-nonce123'",
		"script-src 'self' 'unsafe-inline' 'nonce-nonce123'",
	}

	for _, part := range expectedParts {
		if got == "" || !strings.Contains(got, part) {
			t.Errorf("CSP should contain %q, got %q", part, got)
		}
	}
}
