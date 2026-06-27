package middlewares_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/InsideGallery/fandom/pkg/middlewares"
	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
)

func TestIPRateLimiter_BlocksAfterMax(t *testing.T) {
	t.Parallel()

	app := fiber.New()
	app.Use(middlewares.NewIPRateLimiter(3, 1*time.Minute))
	app.Get("/test", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})

	for i := range 3 {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)

		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("request %d: unexpected error: %v", i+1, err)
		}

		resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d: want 200, got %d", i+1, resp.StatusCode)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/test", nil)

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("blocked request: unexpected error: %v", err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("want 429 after max requests, got %d", resp.StatusCode)
	}

	var body map[string]interface{}

	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode response body: %v", err)
	}

	if body["ok"] != false {
		t.Errorf("want ok=false, got %v", body["ok"])
	}

	if body["error"] != "rate limit exceeded" {
		t.Errorf("want error='rate limit exceeded', got %v", body["error"])
	}
}

func TestIPRateLimiter_AllowsUnderMax(t *testing.T) {
	t.Parallel()

	app := fiber.New()
	app.Use(middlewares.NewIPRateLimiter(10, 1*time.Minute))
	app.Get("/test", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})

	for i := range 5 {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)

		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("request %d: unexpected error: %v", i+1, err)
		}

		resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("request %d: want 200, got %d", i+1, resp.StatusCode)
		}
	}
}

func TestIPRateLimiter_SkipsOptionsRequests(t *testing.T) {
	t.Parallel()

	app := fiber.New()
	app.Use(middlewares.NewIPRateLimiter(1, 1*time.Minute))
	app.Get("/test", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})
	app.Options("/test", func(c fiber.Ctx) error {
		return c.SendStatus(fiber.StatusNoContent)
	})

	// Use the one allowed GET request
	req := httptest.NewRequest(http.MethodGet, "/test", nil)

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	resp.Body.Close()

	// OPTIONS should still work even after limit
	for range 5 {
		optReq := httptest.NewRequest(http.MethodOptions, "/test", nil)

		optResp, optErr := app.Test(optReq)
		if optErr != nil {
			t.Fatalf("OPTIONS: unexpected error: %v", optErr)
		}

		optResp.Body.Close()

		if optResp.StatusCode == http.StatusTooManyRequests {
			t.Error("OPTIONS should not be rate limited")
		}
	}
}

func TestIPRateLimiterWithSkip_SkipsMatchedPath(t *testing.T) {
	t.Parallel()

	app := fiber.New()
	app.Use(middlewares.NewIPRateLimiterWithSkip(1, 1*time.Minute, func(c fiber.Ctx) bool {
		return c.Path() == "/skip"
	}))
	app.Get("/skip", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})
	app.Get("/counted", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})

	for range 3 {
		req := httptest.NewRequest(http.MethodGet, "/skip", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("skip request: unexpected error: %v", err)
		}

		resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("skip request: want 200, got %d", resp.StatusCode)
		}
	}

	first := httptest.NewRequest(http.MethodGet, "/counted", nil)
	firstResp, err := app.Test(first)
	if err != nil {
		t.Fatalf("counted request: unexpected error: %v", err)
	}

	firstResp.Body.Close()
	if firstResp.StatusCode != http.StatusOK {
		t.Fatalf("counted request: want 200, got %d", firstResp.StatusCode)
	}

	second := httptest.NewRequest(http.MethodGet, "/counted", nil)
	secondResp, err := app.Test(second)
	if err != nil {
		t.Fatalf("blocked counted request: unexpected error: %v", err)
	}

	defer secondResp.Body.Close()
	if secondResp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("blocked counted request: want 429, got %d", secondResp.StatusCode)
	}
}

func TestIPRateLimiter_RateLimitHeaders(t *testing.T) {
	t.Parallel()

	app := fiber.New()
	app.Use(middlewares.NewIPRateLimiter(5, 1*time.Minute))
	app.Get("/test", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	defer resp.Body.Close()

	_, _ = io.ReadAll(resp.Body)

	limit := resp.Header.Get("X-RateLimit-Limit")
	if limit != "5" {
		t.Errorf("want X-RateLimit-Limit=5, got %q", limit)
	}

	remaining := resp.Header.Get("X-RateLimit-Remaining")
	if remaining != "4" {
		t.Errorf("want X-RateLimit-Remaining=4, got %q", remaining)
	}

	reset := resp.Header.Get("X-RateLimit-Reset")
	if reset == "" {
		t.Error("want X-RateLimit-Reset header, got empty")
	}
}

func TestIPRateLimiter_RetryAfterOnBlock(t *testing.T) {
	t.Parallel()

	app := fiber.New()
	app.Use(middlewares.NewIPRateLimiter(1, 1*time.Minute))
	app.Get("/test", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	resp, _ := app.Test(req)
	resp.Body.Close()

	req = httptest.NewRequest(http.MethodGet, "/test", nil)

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	defer resp.Body.Close()

	retryAfter := resp.Header.Get("Retry-After")
	if retryAfter == "" {
		t.Error("want Retry-After header on 429, got empty")
	}
}

func TestUserRateLimiter_UsesAccountID(t *testing.T) {
	t.Parallel()

	app := fiber.New()

	// Simulate email auth by setting account claims in locals
	app.Use(func(c fiber.Ctx) error {
		claims := &middlewares.AccountClaim{
			RegisteredClaims: jwt.RegisteredClaims{},
			AccountID:        "account-123",
			Email:            "test@example.com",
			Role:             "user",
		}
		c.Locals("account", claims)

		return c.Next()
	})
	app.Use(middlewares.NewUserRateLimiter(2, 1*time.Minute))
	app.Get("/test", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})

	// Two requests from same account should work
	for i := range 2 {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)

		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("request %d: unexpected error: %v", i+1, err)
		}

		resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d: want 200, got %d", i+1, resp.StatusCode)
		}
	}

	// Third request should be blocked
	req := httptest.NewRequest(http.MethodGet, "/test", nil)

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("want 429 for account rate limit, got %d", resp.StatusCode)
	}
}

func TestUserRateLimiter_UsesNFCUUID(t *testing.T) {
	t.Parallel()

	app := fiber.New()

	// Simulate NFC auth by setting JWT token in locals
	app.Use(func(c fiber.Ctx) error {
		claims := &middlewares.AuthClaim{
			RegisteredClaims: jwt.RegisteredClaims{},
			UUID:             "card-uuid-abc",
			UserID:           "user-456",
			Role:             middlewares.RoleOwner,
			State:            middlewares.AuthStateAuthorized,
		}
		token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		c.Locals("user", token)

		return c.Next()
	})
	app.Use(middlewares.NewUserRateLimiter(2, 1*time.Minute))
	app.Get("/test", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})

	for i := range 2 {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)

		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("request %d: unexpected error: %v", i+1, err)
		}

		resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d: want 200, got %d", i+1, resp.StatusCode)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/test", nil)

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("want 429 for NFC user rate limit, got %d", resp.StatusCode)
	}
}

func TestUserRateLimiter_FallsBackToIP(t *testing.T) {
	t.Parallel()

	app := fiber.New()

	// No auth middleware — no user identity in locals
	app.Use(middlewares.NewUserRateLimiter(2, 1*time.Minute))
	app.Get("/test", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})

	for i := range 2 {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)

		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("request %d: unexpected error: %v", i+1, err)
		}

		resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d: want 200, got %d", i+1, resp.StatusCode)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/test", nil)

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("want 429 for IP fallback rate limit, got %d", resp.StatusCode)
	}
}

func TestUserRateLimiter_SkipsOptionsRequests(t *testing.T) {
	t.Parallel()

	app := fiber.New()
	app.Use(middlewares.NewUserRateLimiter(1, 1*time.Minute))
	app.Get("/test", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})
	app.Options("/test", func(c fiber.Ctx) error {
		return c.SendStatus(fiber.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	resp, _ := app.Test(req)
	resp.Body.Close()

	optReq := httptest.NewRequest(http.MethodOptions, "/test", nil)

	optResp, err := app.Test(optReq)
	if err != nil {
		t.Fatalf("OPTIONS: unexpected error: %v", err)
	}

	defer optResp.Body.Close()

	if optResp.StatusCode == http.StatusTooManyRequests {
		t.Error("OPTIONS should not be rate limited by user limiter")
	}
}

func TestRateLimitConstants(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		got  interface{}
		want interface{}
	}{
		{"DefaultIPMax", middlewares.DefaultIPMax, 100},
		{"DefaultIPWindow", middlewares.DefaultIPWindow, 1 * time.Minute},
		{"AuthIPMax", middlewares.AuthIPMax, 20},
		{"AuthIPWindow", middlewares.AuthIPWindow, 15 * time.Minute},
		{"UserMax", middlewares.UserMax, 60},
		{"UserWindow", middlewares.UserWindow, 1 * time.Minute},
	}

	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s: want %v, got %v", tt.name, tt.want, tt.got)
		}
	}
}

func TestUserRateLimiter_InvalidLocalsType(t *testing.T) {
	t.Parallel()

	app := fiber.New()

	// Set "user" locals to a non-token type
	app.Use(func(c fiber.Ctx) error {
		c.Locals("user", "not-a-token")

		return c.Next()
	})
	app.Use(middlewares.NewUserRateLimiter(2, 1*time.Minute))
	app.Get("/test", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})

	// Should fall back to IP-based key without panicking
	req := httptest.NewRequest(http.MethodGet, "/test", nil)

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("want 200, got %d", resp.StatusCode)
	}
}

func TestUserRateLimiter_AccountLocalsWrongType(t *testing.T) {
	t.Parallel()

	app := fiber.New()

	// Set "account" locals to a non-claim type
	app.Use(func(c fiber.Ctx) error {
		c.Locals("account", "not-a-claim")

		return c.Next()
	})
	app.Use(middlewares.NewUserRateLimiter(2, 1*time.Minute))
	app.Get("/test", func(c fiber.Ctx) error {
		return c.SendString("ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("want 200, got %d", resp.StatusCode)
	}
}
