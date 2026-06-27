package middlewares

import (
	"fmt"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
)

// DefaultCORSOrigins defines the allowed origins for InsideGallery services.
var DefaultCORSOrigins = []string{
	"https://inside.gallery",
	"https://shop.inside.gallery",
	"https://scan.inside.gallery",
	"https://inside-arts.eu",
}

const (
	// DefaultContentSecurityPolicy is the strict baseline CSP for API responses.
	DefaultContentSecurityPolicy = "default-src 'none'; frame-ancestors 'none'"
	// SPAContentSecurityPolicy permits the bundled React app and public media.
	SPAContentSecurityPolicy = "default-src 'self'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; form-action 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: http: https:; font-src 'self' data:; connect-src 'self'"
)

// NewCORS returns a CORS middleware configured with origin whitelisting.
// If origins is nil or empty, DefaultCORSOrigins is used.
func NewCORS(origins []string) fiber.Handler {
	if len(origins) == 0 {
		origins = DefaultCORSOrigins
	}

	return cors.New(cors.Config{
		AllowOrigins:     origins,
		AllowCredentials: true,
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization"},
		MaxAge:           86400,
	})
}

// SecurityHeaders returns middleware that sets standard security response headers.
func SecurityHeaders() fiber.Handler {
	return func(c fiber.Ctx) error {
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("X-Frame-Options", "DENY")
		c.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains; preload")
		c.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Set("Content-Security-Policy", DefaultContentSecurityPolicy)
		c.Set("X-DNS-Prefetch-Control", "off")

		return c.Next()
	}
}

// ConfirmPageContentSecurityPolicy returns a CSP that allows nonce-bound inline
// style/script for scan confirmation HTML pages while keeping strict defaults.
func ConfirmPageContentSecurityPolicy(nonce string) string {
	return fmt.Sprintf(
		"default-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'; style-src 'self' 'unsafe-inline' 'nonce-%s'; script-src 'self' 'unsafe-inline' 'nonce-%s'",
		nonce,
		nonce,
	)
}
