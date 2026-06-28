package handlers

import (
	"log/slog"

	"github.com/InsideGallery/fandom/internal/domain/account"
	"github.com/InsideGallery/fandom/pkg/middlewares"
	"github.com/InsideGallery/fandom/pkg/scope"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
)

type wikiRouteGroups struct {
	Public     fiber.Router
	Proposals  fiber.Router
	Moderation fiber.Router
	Admin      fiber.Router
}

func (h *Handler) useGlobalMiddleware() {
	h.app.Use(
		middlewares.NewCORS(h.corsOrigins),
		middlewares.SecurityHeaders(),
		recover.New(recover.Config{
			EnableStackTrace: true,
			StackTraceHandler: func(_ fiber.Ctx, recovered any) {
				slog.Default().Error("recovered panic", "err", recovered)
			},
		}),
		middlewares.NewIPRateLimiter(h.rateDefaultMax, h.rateDefaultWindow),
	)
}

func newWikiRouteGroups(base fiber.Router, jwtSecret, jwtIssuer, jwtAudience string) wikiRouteGroups {
	return wikiRouteGroups{
		Public:     base,
		Proposals:  base.Group("/proposals", append([]any{noStore}, newWikiScopeChain(jwtSecret, jwtIssuer, jwtAudience)...)...),
		Moderation: base.Group("/moderation", append([]any{noStore}, newWikiWriteScopeChain(jwtSecret, jwtIssuer, jwtAudience)...)...),
		Admin:      base.Group("/admin", append([]any{noStore}, newWikiWriteScopeChain(jwtSecret, jwtIssuer, jwtAudience)...)...),
	}
}

// noStore sets Cache-Control: no-store on every response — used for write-only
// route groups (proposals, moderation, admin, auth) where caching is never safe.
func noStore(c fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "no-store")

	return c.Next()
}

func newWikiScopeChain(jwtSecret, jwtIssuer, jwtAudience string) []any {
	return []any{
		middlewares.NewEmailAuthMiddleware(jwtSecret, jwtIssuer, jwtAudience),
		middlewares.NewScopeAuthMiddleware(jwtSecret),
	}
}

func newWikiWriteScopeChain(jwtSecret, jwtIssuer, jwtAudience string) []any {
	return []any{
		middlewares.NewEmailAuthMiddleware(jwtSecret, jwtIssuer, jwtAudience),
		newWikiWriteScopeMiddleware(),
	}
}

// requireSuperadmin returns a handler that rejects requests from accounts that do not have
// the superadmin role. It must be placed after the JWT auth middleware (which sets claims).
func requireSuperadmin() fiber.Handler {
	return func(c fiber.Ctx) error {
		claims := middlewares.GetAccountClaims(c)
		if claims == nil || claims.RoleID != account.RoleIDSuperadmin {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"ok":    false,
				"error": "superadmin role required",
			})
		}

		return c.Next()
	}
}

func newWikiWriteScopeMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		claims := middlewares.GetAccountClaims(c)
		if claims == nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"ok":    false,
				"error": "unauthorized",
			})
		}

		allowed, ownership := scope.CheckAccess(claims.Scopes, scope.MethodWrite, c.Path())
		if !allowed {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"ok":    false,
				"error": "insufficient permissions",
			})
		}

		c.Locals(middlewares.LocalAccountID, claims.AccountID)
		c.Locals(middlewares.LocalOwnership, ownership)
		c.Locals(middlewares.LocalCapabilities, claims.Capabilities)

		return c.Next()
	}
}
