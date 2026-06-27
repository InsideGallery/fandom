package middlewares

import (
	"github.com/InsideGallery/fandom/pkg/scope"
	"github.com/gofiber/fiber/v3"
)

const (
	// LocalAccountID is the context key for the authenticated account ID.
	LocalAccountID = "account_id"

	// LocalOwnership is the context key for the resolved ownership level ("own" or "admin").
	LocalOwnership = "ownership"

	// LocalCapabilities is the context key for the resolved capabilities slice.
	LocalCapabilities = "capabilities"
)

// HTTPMethodToScope maps an HTTP method string to a scope method ("read" or "write").
func HTTPMethodToScope(httpMethod string) string {
	switch httpMethod {
	case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
		return scope.MethodRead
	default:
		return scope.MethodWrite
	}
}

// NewScopeAuthMiddleware returns a Fiber middleware that enforces scope-based
// access control. It reads account claims set by NewEmailAuthMiddleware, maps
// the HTTP method to a scope method, and checks access via scope.CheckAccess.
//
// On success it stores:
//   - c.Locals("account_id")   - account ID
//   - c.Locals("ownership")    - "own" or "admin"
//   - c.Locals("capabilities") - []string
func NewScopeAuthMiddleware(_ string) fiber.Handler {
	return func(c fiber.Ctx) error {
		claims := GetAccountClaims(c)
		if claims == nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"ok":    false,
				"error": "unauthorized",
			})
		}

		scopeMethod := HTTPMethodToScope(c.Method())

		allowed, ownership := scope.CheckAccess(claims.Scopes, scopeMethod, c.Path())
		if !allowed {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"ok":    false,
				"error": "insufficient permissions",
			})
		}

		c.Locals(LocalAccountID, claims.AccountID)
		c.Locals(LocalOwnership, ownership)
		c.Locals(LocalCapabilities, claims.Capabilities)

		return c.Next()
	}
}

// GetScopeOwnership returns the ownership level from the request context.
// Returns "own" or "admin", or empty string if not set.
func GetScopeOwnership(c fiber.Ctx) string {
	v, ok := c.Locals(LocalOwnership).(string)
	if !ok {
		return ""
	}

	return v
}

// GetScopeCapabilities returns the capabilities slice from the request context.
func GetScopeCapabilities(c fiber.Ctx) []string {
	v, ok := c.Locals(LocalCapabilities).([]string)
	if !ok {
		return nil
	}

	return v
}

// GetScopeAccountID returns the account ID from the request context.
func GetScopeAccountID(c fiber.Ctx) string {
	v, ok := c.Locals(LocalAccountID).(string)
	if !ok {
		return ""
	}

	return v
}
