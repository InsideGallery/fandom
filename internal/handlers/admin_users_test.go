package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/InsideGallery/fandom/internal/domain/account"
	"github.com/InsideGallery/fandom/internal/dto"
	"github.com/InsideGallery/fandom/pkg/middlewares"
	"github.com/gofiber/fiber/v3"
)

func TestAdminListUsersRequiresAdminScopeAndPaginates(t *testing.T) {
	fixture := newAuthTestFixture(t)
	first := fixture.seedAccount(t, "first@example.com", "correct horse", account.RoleIDContributor, nil)
	second := fixture.seedAccount(t, "second@example.com", "correct horse", account.RoleIDModerator, nil)

	adminToken := adminUsersToken(t, account.RoleIDAdmin)
	resp, body := adminUsersRequest(t, fixture.app, http.MethodGet, "/api/v1/wiki/admin/users?page=1&limit=1", adminToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got dto.AccountListResponse
	decodeJSON(t, body, &got)

	if got.Pagination.Page != 1 {
		t.Fatalf("page = %d, want 1", got.Pagination.Page)
	}

	if got.Pagination.Limit != 1 {
		t.Fatalf("limit = %d, want 1", got.Pagination.Limit)
	}

	if got.Pagination.Total != 2 {
		t.Fatalf("total = %d, want 2", got.Pagination.Total)
	}

	if len(got.Accounts) != 1 {
		t.Fatalf("accounts length = %d, want 1", len(got.Accounts))
	}

	if !adminUsersContainsID([]dto.AccountResponse{got.Accounts[0]}, first.ID) &&
		!adminUsersContainsID([]dto.AccountResponse{got.Accounts[0]}, second.ID) {
		t.Fatalf("listed account id = %q, want one of %q or %q", got.Accounts[0].ID, first.ID, second.ID)
	}

	superadminToken := adminUsersToken(t, account.RoleIDSuperadmin)
	resp, body = adminUsersRequest(t, fixture.app, http.MethodGet, "/api/v1/wiki/admin/users", superadminToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("superadmin status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	contributorToken := adminUsersToken(t, account.RoleIDContributor)
	resp, body = adminUsersRequest(t, fixture.app, http.MethodGet, "/api/v1/wiki/admin/users", contributorToken, nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("contributor status = %d, want %d; body = %s", resp.StatusCode, http.StatusForbidden, body)
	}

	resp, body = adminUsersRequest(t, fixture.app, http.MethodGet, "/api/v1/wiki/admin/users", "", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous status = %d, want %d; body = %s", resp.StatusCode, http.StatusUnauthorized, body)
	}
}

func TestAdminUpdateUserRoleChangesRoleID(t *testing.T) {
	fixture := newAuthTestFixture(t)
	target := fixture.seedAccount(t, "target@example.com", "correct horse", account.RoleIDContributor, nil)

	resp, body := adminUsersRequest(
		t,
		fixture.app,
		http.MethodPatch,
		"/api/v1/wiki/admin/users/"+target.ID+"/role",
		adminUsersToken(t, account.RoleIDAdmin),
		dto.UpdateRoleRequest{RoleID: account.RoleIDModerator},
	)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got dto.AccountResponse
	decodeJSON(t, body, &got)

	if got.ID != target.ID {
		t.Fatalf("account id = %q, want %q", got.ID, target.ID)
	}

	if got.RoleID != account.RoleIDModerator {
		t.Fatalf("role_id = %q, want %q", got.RoleID, account.RoleIDModerator)
	}

	stored, err := fixture.accounts.GetByID(context.Background(), target.ID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}

	if stored.RoleID != account.RoleIDModerator {
		t.Fatalf("stored role_id = %q, want %q", stored.RoleID, account.RoleIDModerator)
	}

	resp, body = adminUsersRequest(
		t,
		fixture.app,
		http.MethodPatch,
		"/api/v1/wiki/admin/users/"+target.ID+"/role",
		adminUsersToken(t, account.RoleIDAdmin),
		dto.UpdateRoleRequest{RoleID: "missing-role"},
	)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing role status = %d, want %d; body = %s", resp.StatusCode, http.StatusNotFound, body)
	}
}

func TestAdminSetUserExtraScopesReplacesScopes(t *testing.T) {
	fixture := newAuthTestFixture(t)
	target := fixture.seedAccount(t, "target@example.com", "correct horse", account.RoleIDContributor, nil)

	scopes := []string{" write:admin:/api/v1/wiki/moderation/reports "}
	resp, body := adminUsersRequest(
		t,
		fixture.app,
		http.MethodPatch,
		"/api/v1/wiki/admin/users/"+target.ID+"/scopes",
		adminUsersToken(t, account.RoleIDAdmin),
		dto.SetExtraScopesRequest{ExtraScopes: scopes},
	)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got dto.AccountResponse
	decodeJSON(t, body, &got)

	if len(got.ExtraScopes) != 1 || got.ExtraScopes[0] != "write:admin:/api/v1/wiki/moderation/reports" {
		t.Fatalf("extra_scopes = %v, want trimmed moderation scope", got.ExtraScopes)
	}

	stored, err := fixture.accounts.GetByID(context.Background(), target.ID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}

	if len(stored.ExtraScopes) != 1 || stored.ExtraScopes[0] != "write:admin:/api/v1/wiki/moderation/reports" {
		t.Fatalf("stored extra_scopes = %v, want trimmed moderation scope", stored.ExtraScopes)
	}

	resp, body = adminUsersRequest(
		t,
		fixture.app,
		http.MethodPatch,
		"/api/v1/wiki/admin/users/"+target.ID+"/scopes",
		adminUsersToken(t, account.RoleIDAdmin),
		dto.SetExtraScopesRequest{ExtraScopes: []string{""}},
	)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid scope status = %d, want %d; body = %s", resp.StatusCode, http.StatusBadRequest, body)
	}
}

func adminUsersToken(t *testing.T, roleID string) string {
	t.Helper()

	var scopes []string
	var capabilities []string

	for _, role := range account.PredefinedRoles() {
		if role.ID == roleID {
			scopes = role.Scopes
			capabilities = role.Capabilities

			break
		}
	}

	token, err := middlewares.IssueEmailJWT(
		authTestJWTSecret,
		middlewares.JWTIssuer,
		middlewares.JWTAudienceEmail,
		"actor-"+roleID,
		roleID+"@example.com",
		roleID,
		roleID,
		scopes,
		capabilities,
		time.Hour,
	)
	if err != nil {
		t.Fatalf("IssueEmailJWT(%s) error = %v", roleID, err)
	}

	return token
}

func adminUsersRequest(
	t *testing.T,
	app *fiber.App,
	method string,
	path string,
	token string,
	body interface{},
) (*http.Response, []byte) {
	t.Helper()

	raw := []byte{}
	if body != nil {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			t.Fatalf("json.Marshal() error = %v", err)
		}
	}

	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test() error = %v", err)
	}

	return resp, readBody(t, resp)
}

func adminUsersContainsID(accounts []dto.AccountResponse, id string) bool {
	for _, account := range accounts {
		if account.ID == id {
			return true
		}
	}

	return false
}
