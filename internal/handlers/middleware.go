package handlers

import (
	"log/slog"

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
		middlewares.NewCORS(nil),
		middlewares.SecurityHeaders(),
		recover.New(recover.Config{
			EnableStackTrace: true,
			StackTraceHandler: func(_ fiber.Ctx, recovered any) {
				slog.Default().Error("recovered panic", "err", recovered)
			},
		}),
		middlewares.NewIPRateLimiter(middlewares.DefaultIPMax, middlewares.DefaultIPWindow),
	)
}

func newWikiRouteGroups(api fiber.Router, jwtSecret string) wikiRouteGroups {
	wiki := api.Group("/wiki")

	return wikiRouteGroups{
		Public:     wiki,
		Proposals:  wiki.Group("/proposals", append([]any{noStore}, newWikiScopeChain(jwtSecret)...)...),
		Moderation: wiki.Group("/moderation", append([]any{noStore}, newWikiWriteScopeChain(jwtSecret)...)...),
		Admin:      wiki.Group("/admin", append([]any{noStore}, newWikiWriteScopeChain(jwtSecret)...)...),
	}
}

// noStore sets Cache-Control: no-store on every response — used for write-only
// route groups (proposals, moderation, admin, auth) where caching is never safe.
func noStore(c fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "no-store")

	return c.Next()
}

func newWikiScopeChain(jwtSecret string) []any {
	return []any{
		middlewares.NewEmailAuthMiddleware(jwtSecret),
		middlewares.NewScopeAuthMiddleware(jwtSecret),
	}
}

func newWikiWriteScopeChain(jwtSecret string) []any {
	return []any{
		middlewares.NewEmailAuthMiddleware(jwtSecret),
		newWikiWriteScopeMiddleware(),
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
