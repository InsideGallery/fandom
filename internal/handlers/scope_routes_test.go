package handlers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/InsideGallery/fandom/internal/domain/account"
	"github.com/InsideGallery/fandom/pkg/middlewares"
	"github.com/gofiber/fiber/v3"
)

const wikiScopeRouteTestSecret = "wiki-scope-route-secret" //nolint:gosec // test-only key

func TestWikiRouteGroupsScopeMatrix(t *testing.T) {
	app := fiber.New()
	api := app.Group("/api/v1")
	routes := newWikiRouteGroups(api, wikiScopeRouteTestSecret, middlewares.JWTIssuer, middlewares.JWTAudienceEmail)
	registerWikiScopeProbeRoutes(routes)

	publicStatus := wikiScopeRequestStatus(t, app, http.MethodGet, "/api/v1/wiki/ru/pages", "")
	if publicStatus != http.StatusOK {
		t.Fatalf("public route status = %d, want %d", publicStatus, http.StatusOK)
	}

	tokens := wikiScopeTokensByRole(t)
	roles := []string{
		account.RoleIDReader,
		account.RoleIDContributor,
		account.RoleIDModerator,
		account.RoleIDAdmin,
		account.RoleIDSuperadmin,
	}

	tests := []struct {
		name         string
		method       string
		path         string
		allowedRoles map[string]bool
	}{
		{
			name:   "proposal submit",
			method: http.MethodPost,
			path:   "/api/v1/wiki/proposals",
			allowedRoles: map[string]bool{
				account.RoleIDContributor: true,
				account.RoleIDSuperadmin:  true,
			},
		},
		{
			name:   "proposal nested",
			method: http.MethodPost,
			path:   "/api/v1/wiki/proposals/draft-1",
			allowedRoles: map[string]bool{
				account.RoleIDContributor: true,
				account.RoleIDSuperadmin:  true,
			},
		},
		{
			name:   "moderation list",
			method: http.MethodGet,
			path:   "/api/v1/wiki/moderation/proposals",
			allowedRoles: map[string]bool{
				account.RoleIDModerator:  true,
				account.RoleIDSuperadmin: true,
			},
		},
		{
			name:   "moderation approve",
			method: http.MethodPost,
			path:   "/api/v1/wiki/moderation/proposals/prop-1/approve",
			allowedRoles: map[string]bool{
				account.RoleIDModerator:  true,
				account.RoleIDSuperadmin: true,
			},
		},
		{
			name:   "admin",
			method: http.MethodPost,
			path:   "/api/v1/wiki/admin/users/user-1/role",
			allowedRoles: map[string]bool{
				account.RoleIDAdmin:      true,
				account.RoleIDSuperadmin: true,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name+"/anonymous", func(t *testing.T) {
			got := wikiScopeRequestStatus(t, app, tt.method, tt.path, "")
			if got != http.StatusUnauthorized {
				t.Fatalf("anonymous %s %s status = %d, want %d", tt.method, tt.path, got, http.StatusUnauthorized)
			}
		})

		for _, roleID := range roles {
			roleID := roleID

			t.Run(tt.name+"/"+roleID, func(t *testing.T) {
				want := http.StatusForbidden
				if tt.allowedRoles[roleID] {
					want = http.StatusOK
				}

				got := wikiScopeRequestStatus(t, app, tt.method, tt.path, tokens[roleID])
				if got != want {
					t.Fatalf("%s %s as %s status = %d, want %d", tt.method, tt.path, roleID, got, want)
				}
			})
		}
	}
}

func TestWikiScopePrefixesDoNotWidenToSiblingRoutes(t *testing.T) {
	app := fiber.New()
	api := app.Group("/api/v1")
	registerAdjacentWikiScopeProbeRoutes(api, wikiScopeRouteTestSecret)

	tokens := wikiScopeTokensByRole(t)

	tests := []struct {
		name   string
		roleID string
		path   string
	}{
		{
			name:   "contributor proposals sibling",
			roleID: account.RoleIDContributor,
			path:   "/api/v1/wiki/proposals-archive",
		},
		{
			name:   "moderator moderation sibling",
			roleID: account.RoleIDModerator,
			path:   "/api/v1/wiki/moderation-extra",
		},
		{
			name:   "admin admin sibling",
			roleID: account.RoleIDAdmin,
			path:   "/api/v1/wiki/administrator",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := wikiScopeRequestStatus(t, app, http.MethodPost, tt.path, tokens[tt.roleID])
			if got != http.StatusForbidden {
				t.Fatalf("POST %s as %s status = %d, want %d", tt.path, tt.roleID, got, http.StatusForbidden)
			}

			got = wikiScopeRequestStatus(t, app, http.MethodPost, tt.path, tokens[account.RoleIDSuperadmin])
			if got != http.StatusOK {
				t.Fatalf("POST %s as superadmin status = %d, want %d", tt.path, got, http.StatusOK)
			}
		})
	}
}

func TestNoStoreHeaderOnWriteRouteGroups(t *testing.T) {
	app := fiber.New()
	api := app.Group("/api/v1")
	routes := newWikiRouteGroups(api, wikiScopeRouteTestSecret, middlewares.JWTIssuer, middlewares.JWTAudienceEmail)
	routes.Proposals.Post("/", wikiScopeProbeOK)
	routes.Moderation.Get("/proposals", wikiScopeProbeOK)
	routes.Admin.Post("/users/:id/role", wikiScopeProbeOK)

	// Unauthenticated requests to write groups should still carry no-store
	// because the middleware runs before auth and rejected responses must not be cached.
	cases := []struct {
		name   string
		method string
		path   string
	}{
		{"proposals", http.MethodPost, "/api/v1/wiki/proposals"},
		{"moderation", http.MethodGet, "/api/v1/wiki/moderation/proposals"},
		{"admin", http.MethodPost, "/api/v1/wiki/admin/users/x/role"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("app.Test() error = %v", err)
			}

			defer resp.Body.Close()

			_, _ = io.Copy(io.Discard, resp.Body)

			got := resp.Header.Get("Cache-Control")
			if got != "no-store" {
				t.Fatalf("%s %s Cache-Control = %q, want \"no-store\"", tc.method, tc.path, got)
			}
		})
	}
}

func TestInitRoutesAppliesGlobalSecurityHeaders(t *testing.T) {
	fixture := newAuthTestFixture(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	resp, err := fixture.app.Test(req)
	if err != nil {
		t.Fatalf("app.Test() error = %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusUnauthorized, body)
	}

	if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want %q", got, "nosniff")
	}

	if got := resp.Header.Get("Content-Security-Policy"); got != middlewares.DefaultContentSecurityPolicy {
		t.Fatalf("Content-Security-Policy = %q, want %q", got, middlewares.DefaultContentSecurityPolicy)
	}
}

func TestInitRoutesRejectsUnsafeJWTSecrets(t *testing.T) {
	cases := []struct {
		name    string
		secret  string
		wantErr bool
	}{
		{
			name:    "empty",
			secret:  "",
			wantErr: true,
		},
		{
			name:    "literal placeholder",
			secret:  "change-me-in-production",
			wantErr: true,
		},
		{
			name:    "placeholder prefix",
			secret:  "change-me-before-release",
			wantErr: true,
		},
		{
			name:   "valid",
			secret: wikiScopeRouteTestSecret,
		},
	}

	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			app := fiber.New()
			handler := New(app, account.NewAccountService(nil), testCase.secret)
			handler.SetPublicBaseURL("http://localhost:8080")

			err := handler.InitRoutes()
			if (err != nil) != testCase.wantErr {
				t.Fatalf("InitRoutes() error = %v, wantErr %t", err, testCase.wantErr)
			}
		})
	}
}

func TestInitRoutesRejectsEmptyPublicBaseURL(t *testing.T) {
	app := fiber.New()
	handler := New(app, account.NewAccountService(nil), wikiScopeRouteTestSecret)
	// deliberately omit SetPublicBaseURL

	err := handler.InitRoutes()
	if err == nil {
		t.Fatal("InitRoutes() expected error for empty publicBaseURL, got nil")
	}
}

func registerWikiScopeProbeRoutes(routes wikiRouteGroups) {
	routes.Public.Get("/:lang/pages", wikiScopeProbeOK)
	routes.Proposals.Post("/", wikiScopeProbeOK)
	routes.Proposals.Post("/:id", wikiScopeProbeOK)
	routes.Moderation.Get("/proposals", wikiScopeProbeOK)
	routes.Moderation.Post("/proposals/:id/approve", wikiScopeProbeOK)
	routes.Admin.Post("/users/:id/role", wikiScopeProbeOK)
}

func registerAdjacentWikiScopeProbeRoutes(api fiber.Router, jwtSecret string) {
	wiki := api.Group("/wiki", newWikiScopeChain(jwtSecret, middlewares.JWTIssuer, middlewares.JWTAudienceEmail)...)

	wiki.Post("/proposals-archive", wikiScopeProbeOK)
	wiki.Post("/moderation-extra", wikiScopeProbeOK)
	wiki.Post("/administrator", wikiScopeProbeOK)
}

func wikiScopeProbeOK(c fiber.Ctx) error {
	return c.SendStatus(fiber.StatusOK)
}

func wikiScopeTokensByRole(t *testing.T) map[string]string {
	t.Helper()

	tokens := make(map[string]string)
	for _, role := range account.PredefinedRoles() {
		token, err := middlewares.IssueEmailJWT(
			wikiScopeRouteTestSecret,
			middlewares.JWTIssuer,
			middlewares.JWTAudienceEmail,
			"account-"+role.ID,
			role.ID+"@example.com",
			role.ID,
			role.ID,
			role.Scopes,
			role.Capabilities,
			time.Hour,
		)
		if err != nil {
			t.Fatalf("IssueEmailJWT(%s) error = %v", role.ID, err)
		}

		tokens[role.ID] = token
	}

	return tokens
}

func wikiScopeRequestStatus(t *testing.T, app *fiber.App, method, path, token string) int {
	t.Helper()

	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test(%s %s) error = %v", method, path, err)
	}
	defer resp.Body.Close()

	_, _ = io.Copy(io.Discard, resp.Body)

	return resp.StatusCode
}
