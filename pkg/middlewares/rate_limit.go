package middlewares

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
	"github.com/golang-jwt/jwt/v5"
)

const (
	// DefaultIPMax is the per-IP request limit for general API endpoints.
	DefaultIPMax = 100

	// DefaultIPWindow is the time window for general per-IP limits.
	DefaultIPWindow = 1 * time.Minute

	// AuthIPMax is the per-IP limit for authentication endpoints.
	AuthIPMax = 20

	// AuthIPWindow is the time window for authentication rate limits.
	AuthIPWindow = 15 * time.Minute

	// ScanIPMax is the per-IP limit for NFC scan endpoints.
	ScanIPMax = 30

	// ScanIPWindow is the time window for scan rate limits.
	ScanIPWindow = 1 * time.Minute

	// ChallengePollingMax is the per-IP limit for challenge status polling (2 req/sec).
	ChallengePollingMax = 2

	// ChallengePollingWindow is the time window for challenge polling limits.
	ChallengePollingWindow = 1 * time.Second

	// UserMax is the per-user request limit per window.
	UserMax = 60

	// UserWindow is the time window for per-user limits.
	UserWindow = 1 * time.Minute

	// ProposalIPMax is the per-IP limit for proposal submission endpoints.
	ProposalIPMax = 20

	// ProposalIPWindow is the time window for proposal submission rate limits.
	ProposalIPWindow = 15 * time.Minute
)

// NewIPRateLimiter returns middleware that limits requests per client IP.
// OPTIONS requests are skipped to avoid blocking CORS preflight.
func NewIPRateLimiter(maxRequests int, window time.Duration) fiber.Handler {
	return NewIPRateLimiterWithSkip(maxRequests, window, nil)
}

// NewIPRateLimiterWithSkip returns middleware that limits requests per client
// IP and supports a custom skip predicate in addition to OPTIONS preflight.
func NewIPRateLimiterWithSkip(
	maxRequests int,
	window time.Duration,
	skip func(c fiber.Ctx) bool,
) fiber.Handler {
	if skip == nil {
		skip = func(fiber.Ctx) bool { return false }
	}

	return limiter.New(limiter.Config{
		Max:        maxRequests,
		Expiration: window,
		KeyGenerator: func(c fiber.Ctx) string {
			return c.IP()
		},
		LimitReached: rateLimitResponse,
		Next: func(c fiber.Ctx) bool {
			return c.Method() == fiber.MethodOptions || skip(c)
		},
	})
}

// NewUserRateLimiter returns middleware that limits requests per authenticated
// user. It extracts the user identity from JWT claims set by auth middleware:
// account ID for email auth, card UUID for NFC auth. Falls back to IP.
// Must be placed after auth middleware in the chain.
func NewUserRateLimiter(maxRequests int, window time.Duration) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:          maxRequests,
		Expiration:   window,
		KeyGenerator: userKeyGenerator,
		LimitReached: rateLimitResponse,
		Next: func(c fiber.Ctx) bool {
			return c.Method() == fiber.MethodOptions
		},
	})
}

func userKeyGenerator(c fiber.Ctx) string {
	if claims := GetAccountClaims(c); claims != nil {
		return "user:" + claims.AccountID
	}

	if userToken := c.Locals("user"); userToken != nil {
		if token, ok := userToken.(*jwt.Token); ok {
			if claims, ok := token.Claims.(*AuthClaim); ok {
				return "nfc:" + claims.UUID
			}
		}
	}

	return "ip:" + c.IP()
}

func rateLimitResponse(c fiber.Ctx) error {
	return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
		"ok":    false,
		"error": "rate limit exceeded",
	})
}
