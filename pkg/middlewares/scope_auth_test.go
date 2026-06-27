package middlewares

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/InsideGallery/fandom/pkg/scope"
	"github.com/InsideGallery/fandom/pkg/storage/models"
	"github.com/gofiber/fiber/v3"
)

const scopeTestSecret = "scope-test-secret" //nolint:gosec // test-only key (WA-165 S-008)

// issueScopeToken is a test helper that issues a Bearer JWT for scope middleware tests.
func issueScopeToken(t *testing.T, accountID, email, role string, scopes, capabilities []string) string {
	t.Helper()

	return issueScopeTokenWithRoleID(t, accountID, email, role, "", scopes, capabilities)
}

func issueScopeTokenWithRoleID(
	t *testing.T,
	accountID, email, role, roleID string,
	scopes, capabilities []string,
) string {
	t.Helper()

	token, err := IssueEmailJWT(scopeTestSecret, JWTIssuer, JWTAudienceEmail, accountID, email, role, roleID, scopes, capabilities, time.Hour)
	if err != nil {
		t.Fatalf("issue JWT: %v", err)
	}

	return token
}

// setupScopeTestApp creates a Fiber app with EmailAuth + ScopeAuth middleware
// and a catch-all handler that returns 200 with context values.
func setupScopeTestApp(t *testing.T) *fiber.App {
	t.Helper()

	app := fiber.New()

	app.Use(
		NewEmailAuthMiddleware(scopeTestSecret, JWTIssuer, JWTAudienceEmail),
		NewScopeAuthMiddleware(scopeTestSecret),
	)

	app.All("/*", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"ok":           true,
			"ownership":    GetScopeOwnership(c),
			"capabilities": GetScopeCapabilities(c),
			"account_id":   GetScopeAccountID(c),
		})
	})

	return app
}

func scopeDoRequest(t *testing.T, app *fiber.App, method, path, token string) *http.Response {
	t.Helper()

	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}

	return resp
}

func TestHTTPMethodToScope(t *testing.T) {
	tests := []struct {
		httpMethod string
		want       string
	}{
		{fiber.MethodGet, scope.MethodRead},
		{fiber.MethodHead, scope.MethodRead},
		{fiber.MethodOptions, scope.MethodRead},
		{fiber.MethodPost, scope.MethodWrite},
		{fiber.MethodPut, scope.MethodWrite},
		{fiber.MethodPatch, scope.MethodWrite},
		{fiber.MethodDelete, scope.MethodWrite},
	}

	for _, tt := range tests {
		t.Run(tt.httpMethod, func(t *testing.T) {
			got := HTTPMethodToScope(tt.httpMethod)
			if got != tt.want {
				t.Errorf("HTTPMethodToScope(%q) = %q, want %q", tt.httpMethod, got, tt.want)
			}
		})
	}
}

func TestNewScopeAuthMiddleware_NoClaims(t *testing.T) {
	app := setupScopeTestApp(t)

	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/admin/users", "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusUnauthorized)
	}
}

func TestNewScopeAuthMiddleware_InvalidToken(t *testing.T) {
	app := setupScopeTestApp(t)

	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/admin/users", "bad-token")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusUnauthorized)
	}
}

func TestNewScopeAuthMiddleware_BackwardCompat_AdminNoScopes(t *testing.T) {
	app := setupScopeTestApp(t)
	token := issueScopeToken(t, "admin-1", "admin@example.com", "admin", nil, nil)

	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/admin/users", token)
	if resp.StatusCode != http.StatusForbidden {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, want 403; body = %s", resp.StatusCode, body)
	}
}

func TestNewScopeAuthMiddleware_PlatformAdminRoleIDNoScopesDenied(t *testing.T) {
	app := setupScopeTestApp(t)

	// Mismatch on purpose: role_id is canonical for authorization.
	token := issueScopeTokenWithRoleID(
		t,
		"admin-2",
		"admin2@example.com",
		"owner",
		models.RoleIDPlatformAdmin,
		nil,
		nil,
	)

	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/admin/users", token)
	if resp.StatusCode != http.StatusForbidden {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, want 403; body = %s", resp.StatusCode, body)
	}
}

func TestNewScopeAuthMiddleware_BackwardCompat_RoleIDMismatchDeniesLegacyRole(t *testing.T) {
	app := setupScopeTestApp(t)

	// Mismatch on purpose: role_id is canonical and should deny admin access.
	token := issueScopeTokenWithRoleID(
		t,
		"user-2",
		"user2@example.com",
		"admin",
		"owner",
		nil,
		nil,
	)

	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/admin/users", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", resp.StatusCode)
	}
}

func TestNewScopeAuthMiddleware_BackwardCompat_NonAdminNoScopes(t *testing.T) {
	app := setupScopeTestApp(t)
	token := issueScopeToken(t, "user-1", "user@example.com", "owner", nil, nil)

	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/dashboard/artworks", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusForbidden)
	}
}

func TestNewScopeAuthMiddleware_LegacySellerOnboarding_AllowsGalleryWithoutScopes(t *testing.T) {
	app := setupScopeTestApp(t)
	token := issueScopeTokenWithRoleID(
		t,
		"gallery-1",
		"gallery@example.com",
		"gallery",
		models.RoleIDGallery,
		nil,
		nil,
	)

	resp := scopeDoRequest(t, app, http.MethodPost, "/v1/art/dashboard/seller/onboard", token)
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, want 200; body = %s", resp.StatusCode, body)
	}

	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), `"ownership":"own"`) {
		t.Errorf("expected ownership own, got: %s", body)
	}
}

func TestNewScopeAuthMiddleware_LegacySellerOnboarding_DeniesUnrelatedRoleWithoutScopes(t *testing.T) {
	app := setupScopeTestApp(t)
	token := issueScopeTokenWithRoleID(
		t,
		"expert-1",
		"expert@example.com",
		"art-expert",
		models.RoleIDArtExpert,
		nil,
		nil,
	)

	resp := scopeDoRequest(t, app, http.MethodPost, "/v1/art/dashboard/seller/onboard", token)
	if resp.StatusCode != http.StatusForbidden {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, want 403; body = %s", resp.StatusCode, body)
	}
}

func TestNewScopeAuthMiddleware_ScopesAllowed(t *testing.T) {
	app := setupScopeTestApp(t)
	token := issueScopeToken(t, "owner-1", "owner@example.com", "owner",
		[]string{"read:own:/v1/art/dashboard/*"}, nil)

	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/dashboard/artworks", token)
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, want 200; body = %s", resp.StatusCode, body)
	}
}

func TestNewScopeAuthMiddleware_ScopesDenied(t *testing.T) {
	app := setupScopeTestApp(t)
	token := issueScopeToken(t, "owner-1", "owner@example.com", "owner",
		[]string{"read:own:/v1/art/dashboard/*"}, nil)

	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/admin/users", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusForbidden)
	}
}

func TestNewScopeAuthMiddleware_WriteMethodDeniedByReadScope(t *testing.T) {
	app := setupScopeTestApp(t)
	token := issueScopeToken(t, "reader-1", "reader@example.com", "owner",
		[]string{"read:own:/v1/art/dashboard/*"}, nil)

	resp := scopeDoRequest(t, app, http.MethodPost, "/v1/art/dashboard/artworks", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("POST with read-only scope: status = %d, want %d", resp.StatusCode, http.StatusForbidden)
	}
}

func TestNewScopeAuthMiddleware_OwnershipOwn(t *testing.T) {
	app := setupScopeTestApp(t)
	token := issueScopeToken(t, "owner-1", "owner@example.com", "owner",
		[]string{"read:own:/v1/art/dashboard/*"}, nil)

	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/dashboard/artworks", token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), `"own"`) {
		t.Errorf("expected ownership 'own' in response, got: %s", body)
	}
}

func TestNewScopeAuthMiddleware_OwnershipAdmin(t *testing.T) {
	app := setupScopeTestApp(t)
	token := issueScopeToken(t, "admin-1", "admin@example.com", "platform-admin",
		[]string{"*:admin:/v1/art/admin/*"}, nil)

	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/admin/users", token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), `"admin"`) {
		t.Errorf("expected ownership 'admin' in response, got: %s", body)
	}
}

func TestNewScopeAuthMiddleware_CapabilitiesStored(t *testing.T) {
	app := fiber.New()

	var captured []string

	app.Use(
		NewEmailAuthMiddleware(scopeTestSecret, JWTIssuer, JWTAudienceEmail),
		NewScopeAuthMiddleware(scopeTestSecret),
	)

	app.Get("/*", func(c fiber.Ctx) error {
		captured = GetScopeCapabilities(c)

		return c.SendStatus(fiber.StatusOK)
	})

	capabilities := []string{"gallery-analytics", "export-provenance"}
	token := issueScopeToken(t, "g-1", "g@example.com", "gallery",
		[]string{"read:admin:/v1/art/provenances/*"}, capabilities)

	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/provenances/abc", token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	if len(captured) != len(capabilities) {
		t.Fatalf("capabilities len = %d, want %d", len(captured), len(capabilities))
	}

	for i, c := range capabilities {
		if captured[i] != c {
			t.Errorf("capability[%d] = %q, want %q", i, captured[i], c)
		}
	}
}

func TestNewScopeAuthMiddleware_AccountIDStored(t *testing.T) {
	app := fiber.New()

	var captured string

	app.Use(
		NewEmailAuthMiddleware(scopeTestSecret, JWTIssuer, JWTAudienceEmail),
		NewScopeAuthMiddleware(scopeTestSecret),
	)

	app.Get("/*", func(c fiber.Ctx) error {
		captured = GetScopeAccountID(c)

		return c.SendStatus(fiber.StatusOK)
	})

	token := issueScopeToken(t, "acc-42", "user@example.com", "owner",
		[]string{"read:own:/v1/art/dashboard/*"}, nil)

	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/dashboard/artworks", token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	if captured != "acc-42" {
		t.Errorf("GetScopeAccountID() = %q, want %q", captured, "acc-42")
	}
}

func TestNewScopeAuthMiddleware_SuperadminWildcard(t *testing.T) {
	app := setupScopeTestApp(t)

	roles := models.PredefinedRoles()

	var superadmin models.Role

	for _, r := range roles {
		if r.ID == models.RoleIDSuperadmin {
			superadmin = r

			break
		}
	}

	token := issueScopeToken(t, "sa-1", "super@example.com", "superadmin", superadmin.Scopes, nil)

	paths := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/v1/art/admin/users"},
		{http.MethodPost, "/v1/art/admin/cards"},
		{http.MethodPatch, "/v1/art/admin/passport-requests/abc/approve"},
		{http.MethodGet, "/v1/art/dashboard/artworks"},
		{http.MethodDelete, "/v1/art/admin/cards/xyz"},
	}

	for _, p := range paths {
		resp := scopeDoRequest(t, app, p.method, p.path, token)
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Errorf("superadmin %s %s: status = %d, want 200; body = %s", p.method, p.path, resp.StatusCode, body)
		}
	}
}

func TestNewScopeAuthMiddleware_PlatformAdminAllPaths(t *testing.T) {
	app := setupScopeTestApp(t)

	roles := models.PredefinedRoles()

	var platformAdmin models.Role

	for _, r := range roles {
		if r.ID == models.RoleIDPlatformAdmin {
			platformAdmin = r

			break
		}
	}

	token := issueScopeToken(t, "pa-1", "padmin@example.com", "platform-admin", platformAdmin.Scopes, nil)

	allowed := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/v1/art/admin/users"},
		{http.MethodPost, "/v1/art/admin/cards"},
		{http.MethodGet, "/v1/art/dashboard/artworks"},
		{http.MethodPatch, "/v1/art/dashboard/profile"},
		{http.MethodPost, "/v1/art/marketplace/item1/buy"},
	}

	for _, p := range allowed {
		resp := scopeDoRequest(t, app, p.method, p.path, token)
		if resp.StatusCode != http.StatusOK {
			t.Errorf("platform-admin %s %s: status = %d, want 200", p.method, p.path, resp.StatusCode)
		}
	}
}

func TestNewScopeAuthMiddleware_OwnerRoleDeniedAdmin(t *testing.T) {
	app := setupScopeTestApp(t)

	roles := models.PredefinedRoles()

	var owner models.Role

	for _, r := range roles {
		if r.ID == models.RoleIDOwner {
			owner = r

			break
		}
	}

	token := issueScopeToken(t, "owner-1", "owner@example.com", "owner", owner.Scopes, nil)

	// Owner can read dashboard.
	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/dashboard/artworks", token)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("owner GET /v1/art/dashboard/artworks: status = %d, want 200", resp.StatusCode)
	}

	// Owner can write dashboard.
	resp = scopeDoRequest(t, app, http.MethodPost, "/v1/art/dashboard/passport-request", token)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("owner POST /v1/art/dashboard/passport-request: status = %d, want 200", resp.StatusCode)
	}

	// Owner cannot access admin.
	resp = scopeDoRequest(t, app, http.MethodGet, "/v1/art/admin/users", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("owner GET /v1/art/admin/users: status = %d, want 403", resp.StatusCode)
	}
}

func TestNewScopeAuthMiddleware_ArtistDeniedDashboardWrite(t *testing.T) {
	app := setupScopeTestApp(t)

	roles := models.PredefinedRoles()

	var artist models.Role

	for _, r := range roles {
		if r.ID == models.RoleIDArtist {
			artist = r

			break
		}
	}

	token := issueScopeToken(t, "artist-1", "artist@example.com", "artist", artist.Scopes, nil)

	// Artist can read dashboard.
	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/dashboard/artworks", token)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("artist GET /v1/art/dashboard/artworks: status = %d, want 200", resp.StatusCode)
	}

	// Artist can write profile (specific path scope).
	resp = scopeDoRequest(t, app, http.MethodPatch, "/v1/art/dashboard/profile", token)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("artist PATCH /v1/art/dashboard/profile: status = %d, want 200", resp.StatusCode)
	}

	// Artist cannot write to general dashboard (no write:own:/v1/art/dashboard/*).
	resp = scopeDoRequest(t, app, http.MethodPost, "/v1/art/dashboard/passport-request", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("artist POST /v1/art/dashboard/passport-request: status = %d, want 403", resp.StatusCode)
	}

	// Artist cannot access admin.
	resp = scopeDoRequest(t, app, http.MethodGet, "/v1/art/admin/users", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("artist GET /v1/art/admin/users: status = %d, want 403", resp.StatusCode)
	}
}

func TestNewScopeAuthMiddleware_GalleryReadOnlyProvenance(t *testing.T) {
	app := setupScopeTestApp(t)

	roles := models.PredefinedRoles()

	var gallery models.Role

	for _, r := range roles {
		if r.ID == models.RoleIDGallery {
			gallery = r

			break
		}
	}

	token := issueScopeToken(t, "gallery-1", "gallery@example.com", "gallery", gallery.Scopes, gallery.Capabilities)

	// Gallery can read provenance.
	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/provenances/abc", token)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("gallery GET /v1/art/provenances/abc: status = %d, want 200", resp.StatusCode)
	}

	// Gallery cannot write to provenance (read-only scope).
	resp = scopeDoRequest(t, app, http.MethodPost, "/v1/art/provenances/abc", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("gallery POST /v1/art/provenances/abc: status = %d, want 403", resp.StatusCode)
	}

	// Gallery cannot access admin.
	resp = scopeDoRequest(t, app, http.MethodGet, "/v1/art/admin/users", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("gallery GET /v1/art/admin/users: status = %d, want 403", resp.StatusCode)
	}
}

func TestNewScopeAuthMiddleware_PassportManagerLimited(t *testing.T) {
	app := setupScopeTestApp(t)

	roles := models.PredefinedRoles()

	var pm models.Role

	for _, r := range roles {
		if r.ID == models.RoleIDPassportManager {
			pm = r

			break
		}
	}

	token := issueScopeToken(t, "pm-1", "pm@example.com", "passport-manager", pm.Scopes, nil)

	// Passport manager can manage passport requests.
	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/admin/passport-requests/abc", token)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("passport-manager GET passport-requests: status = %d, want 200", resp.StatusCode)
	}

	// Passport manager can manage cards.
	resp = scopeDoRequest(t, app, http.MethodPost, "/v1/art/admin/cards/new", token)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("passport-manager POST cards: status = %d, want 200", resp.StatusCode)
	}

	// Passport manager cannot access users.
	resp = scopeDoRequest(t, app, http.MethodGet, "/v1/art/admin/users", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("passport-manager GET users: status = %d, want 403", resp.StatusCode)
	}

	// Passport manager cannot access provenance.
	resp = scopeDoRequest(t, app, http.MethodGet, "/v1/art/admin/provenance/pending", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("passport-manager GET provenance: status = %d, want 403", resp.StatusCode)
	}
}

func TestNewScopeAuthMiddleware_ArtExpertLimited(t *testing.T) {
	app := setupScopeTestApp(t)

	roles := models.PredefinedRoles()

	var expert models.Role

	for _, r := range roles {
		if r.ID == models.RoleIDArtExpert {
			expert = r

			break
		}
	}

	token := issueScopeToken(t, "expert-1", "expert@example.com", "art-expert", expert.Scopes, expert.Capabilities)

	// Art expert can manage provenance.
	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/admin/provenance/pending", token)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("art-expert GET provenance: status = %d, want 200", resp.StatusCode)
	}

	resp = scopeDoRequest(t, app, http.MethodPatch, "/v1/art/admin/provenance/abc/verify", token)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("art-expert PATCH provenance verify: status = %d, want 200", resp.StatusCode)
	}

	// Art expert cannot access users.
	resp = scopeDoRequest(t, app, http.MethodGet, "/v1/art/admin/users", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("art-expert GET users: status = %d, want 403", resp.StatusCode)
	}

	// Art expert cannot access dashboard.
	resp = scopeDoRequest(t, app, http.MethodGet, "/v1/art/dashboard/artworks", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("art-expert GET dashboard: status = %d, want 403", resp.StatusCode)
	}
}

func TestNewScopeAuthMiddleware_NoScopesDoNotSetAdminOwnership(t *testing.T) {
	app := fiber.New()

	var ownership string

	app.Use(
		NewEmailAuthMiddleware(scopeTestSecret, JWTIssuer, JWTAudienceEmail),
		NewScopeAuthMiddleware(scopeTestSecret),
	)

	app.Get("/*", func(c fiber.Ctx) error {
		ownership = GetScopeOwnership(c)

		return c.SendStatus(fiber.StatusOK)
	})

	token := issueScopeTokenWithRoleID(
		t,
		"admin-1",
		"admin@example.com",
		"admin",
		models.RoleIDPlatformAdmin,
		nil,
		nil,
	)

	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/admin/users", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("no-scope admin token: status = %d, want 403", resp.StatusCode)
	}

	if ownership != "" {
		t.Errorf("ownership = %q, want empty", ownership)
	}
}

func TestGetScopeOwnership_NotSet(t *testing.T) {
	app := fiber.New()

	var got string

	app.Get("/test", func(c fiber.Ctx) error {
		got = GetScopeOwnership(c)

		return c.SendStatus(fiber.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)

	_, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}

	if got != "" {
		t.Errorf("GetScopeOwnership() = %q, want empty", got)
	}
}

func TestGetScopeCapabilities_NotSet(t *testing.T) {
	app := fiber.New()

	var got []string

	app.Get("/test", func(c fiber.Ctx) error {
		got = GetScopeCapabilities(c)

		return c.SendStatus(fiber.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)

	_, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}

	if got != nil {
		t.Errorf("GetScopeCapabilities() = %v, want nil", got)
	}
}

func TestGetScopeAccountID_NotSet(t *testing.T) {
	app := fiber.New()

	var got string

	app.Get("/test", func(c fiber.Ctx) error {
		got = GetScopeAccountID(c)

		return c.SendStatus(fiber.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)

	_, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}

	if got != "" {
		t.Errorf("GetScopeAccountID() = %q, want empty", got)
	}
}

func TestNewScopeAuthMiddleware_MostPermissiveOwnershipWins(t *testing.T) {
	app := fiber.New()

	var ownership string

	app.Use(
		NewEmailAuthMiddleware(scopeTestSecret, JWTIssuer, JWTAudienceEmail),
		NewScopeAuthMiddleware(scopeTestSecret),
	)

	app.Get("/*", func(c fiber.Ctx) error {
		ownership = GetScopeOwnership(c)

		return c.SendStatus(fiber.StatusOK)
	})

	// Token has both own and admin scopes for the same path.
	token := issueScopeToken(t, "user-1", "user@example.com", "owner",
		[]string{
			"read:own:/v1/art/dashboard/*",
			"read:admin:/v1/art/dashboard/*",
		}, nil)

	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/dashboard/artworks", token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	if ownership != scope.OwnershipAdmin {
		t.Errorf("ownership = %q, want %q (most permissive wins)", ownership, scope.OwnershipAdmin)
	}
}

func TestNewScopeAuthMiddleware_NoScopesDoNotStoreCapabilities(t *testing.T) {
	app := fiber.New()

	var captured []string

	app.Use(
		NewEmailAuthMiddleware(scopeTestSecret, JWTIssuer, JWTAudienceEmail),
		NewScopeAuthMiddleware(scopeTestSecret),
	)

	app.Get("/*", func(c fiber.Ctx) error {
		captured = GetScopeCapabilities(c)

		return c.SendStatus(fiber.StatusOK)
	})

	capabilities := []string{"special-cap"}
	token := issueScopeTokenWithRoleID(
		t,
		"admin-1",
		"admin@example.com",
		"admin",
		models.RoleIDPlatformAdmin,
		nil,
		capabilities,
	)

	resp := scopeDoRequest(t, app, http.MethodGet, "/v1/art/admin/users", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", resp.StatusCode)
	}

	if captured != nil {
		t.Errorf("capabilities = %v, want nil", captured)
	}
}
