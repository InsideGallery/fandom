package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"
	"time"

	"github.com/InsideGallery/fandom/internal/domain/account"
	"github.com/InsideGallery/fandom/internal/dto"
	"github.com/InsideGallery/fandom/pkg/middlewares"
	"github.com/InsideGallery/fandom/pkg/storage/models"
	"github.com/gofiber/fiber/v3"
	"golang.org/x/crypto/bcrypt"
)

const authTestJWTSecret = "auth-test-jwt-secret" //nolint:gosec // test-only key

type authTestFixture struct {
	app      *fiber.App
	handler  *Handler
	service  *account.AccountService
	accounts *authTestAccountRepository
	roles    *authTestRoleRepository
}

type authTestAccountRepository struct {
	accounts map[string]*account.Account
}

func newAuthTestAccountRepository() *authTestAccountRepository {
	return &authTestAccountRepository{
		accounts: make(map[string]*account.Account),
	}
}

func (r *authTestAccountRepository) CreateAccount(_ context.Context, acc *account.Account) error {
	for _, existing := range r.accounts {
		if existing.Email == acc.Email {
			return account.ErrAccountAlreadyExists
		}
	}

	r.accounts[acc.ID] = acc

	return nil
}

func (r *authTestAccountRepository) GetByEmail(_ context.Context, email string) (*account.Account, error) {
	normalizedEmail := account.NormalizeEmail(email)
	for _, acc := range r.accounts {
		if acc.Email == normalizedEmail {
			return acc, nil
		}
	}

	return nil, account.ErrAccountNotFound
}

func (r *authTestAccountRepository) GetByID(_ context.Context, id string) (*account.Account, error) {
	acc, ok := r.accounts[id]
	if !ok {
		return nil, account.ErrAccountNotFound
	}

	return acc, nil
}

func (r *authTestAccountRepository) ListAccounts(_ context.Context, offset, limit int64, role string) ([]*account.Account, error) {
	accounts := make([]*account.Account, 0, len(r.accounts))
	for _, acc := range r.accounts {
		if role == "" || acc.RoleID == role {
			accounts = append(accounts, acc)
		}
	}

	sort.Slice(accounts, func(i, j int) bool {
		return accounts[i].ID < accounts[j].ID
	})

	if offset >= int64(len(accounts)) {
		return []*account.Account{}, nil
	}

	end := offset + limit
	if end > int64(len(accounts)) {
		end = int64(len(accounts))
	}

	return accounts[offset:end], nil
}

func (r *authTestAccountRepository) CountAccounts(_ context.Context, role string) (int64, error) {
	if role == "" {
		return int64(len(r.accounts)), nil
	}

	count := int64(0)
	for _, acc := range r.accounts {
		if acc.RoleID == role {
			count++
		}
	}

	return count, nil
}

func (r *authTestAccountRepository) UpdateRole(_ context.Context, id, roleID string) error {
	acc, ok := r.accounts[id]
	if !ok {
		return account.ErrAccountNotFound
	}

	acc.RoleID = roleID

	return nil
}

func (r *authTestAccountRepository) SetExtraScopes(_ context.Context, id string, scopes []string) error {
	acc, ok := r.accounts[id]
	if !ok {
		return account.ErrAccountNotFound
	}

	acc.ExtraScopes = scopes

	return nil
}

func (r *authTestAccountRepository) UpdatePassword(_ context.Context, id, passwordHash string) error {
	acc, ok := r.accounts[id]
	if !ok {
		return account.ErrAccountNotFound
	}

	acc.Password = passwordHash

	return nil
}

func (r *authTestAccountRepository) SetEmailConfirmation(_ context.Context, id, tokenHash string, expiresAt time.Time) error {
	acc, ok := r.accounts[id]
	if !ok {
		return account.ErrAccountNotFound
	}

	acc.EmailConfirmationTokenHash = tokenHash
	acc.EmailConfirmationExpiresAt = &expiresAt

	return nil
}

func (r *authTestAccountRepository) GetByEmailConfirmationTokenHash(_ context.Context, tokenHash string) (*account.Account, error) {
	for _, acc := range r.accounts {
		if acc.EmailConfirmationTokenHash == tokenHash {
			return acc, nil
		}
	}

	return nil, account.ErrAccountNotFound
}

func (r *authTestAccountRepository) ConfirmEmail(_ context.Context, id string, confirmedAt time.Time) error {
	acc, ok := r.accounts[id]
	if !ok {
		return account.ErrAccountNotFound
	}

	acc.EmailConfirmedAt = &confirmedAt
	acc.EmailConfirmationTokenHash = ""
	acc.EmailConfirmationExpiresAt = nil

	return nil
}

func (r *authTestAccountRepository) NamesByIDs(_ context.Context, ids []string) (map[string]account.AuthorRef, error) {
	result := make(map[string]account.AuthorRef, len(ids))
	for _, id := range ids {
		if acc, ok := r.accounts[id]; ok {
			result[id] = account.AuthorRef{ID: acc.ID, Name: acc.Email, Email: acc.Email}
		}
	}
	return result, nil
}

type authTestRoleRepository struct {
	roles map[string]*models.Role
}

func newAuthTestRoleRepository() *authTestRoleRepository {
	roles := make(map[string]*models.Role)
	for _, role := range account.PredefinedRoles() {
		roleCopy := role
		roles[role.ID] = &roleCopy
	}

	roles[account.DefaultRegisteredRoleID].Capabilities = []string{"wiki-propose"}

	return &authTestRoleRepository{roles: roles}
}

func (r *authTestRoleRepository) GetByID(_ context.Context, id string) (*models.Role, error) {
	role, ok := r.roles[id]
	if !ok {
		return nil, account.ErrRoleNotFound
	}

	return role, nil
}

func newAuthTestFixture(t *testing.T) *authTestFixture {
	t.Helper()

	accounts := newAuthTestAccountRepository()
	roles := newAuthTestRoleRepository()
	service := account.NewAccountService(
		accounts,
		account.WithPasswordHashCost(bcrypt.MinCost),
		account.WithRoleRepository(roles),
	)
	app := fiber.New()
	handler := New(app, service, authTestJWTSecret)
	handler.SetPublicBaseURL("http://localhost:8080")

	if err := handler.InitRoutes(); err != nil {
		t.Fatalf("InitRoutes() error = %v", err)
	}

	return &authTestFixture{
		app:      app,
		handler:  handler,
		service:  service,
		accounts: accounts,
		roles:    roles,
	}
}

func (f *authTestFixture) seedAccount(t *testing.T, email, password, roleID string, extraScopes []string) *account.Account {
	t.Helper()

	acc, err := f.service.CreateAccount(context.Background(), account.CreateAccountInput{
		Email:       email,
		Password:    password,
		RoleID:      roleID,
		ExtraScopes: extraScopes,
	})
	if err != nil {
		t.Fatalf("CreateAccount() error = %v", err)
	}

	return acc
}

func TestRegisterCreatesContributorAccount(t *testing.T) {
	fixture := newAuthTestFixture(t)

	resp, body := authPostJSON(t, fixture.app, "/api/v1/auth/register", dto.RegisterRequest{
		Email:           " NewUser@Example.COM ",
		Password:        "correct horse",
		ConfirmPassword: "correct horse",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got dto.RegisterResponse
	decodeJSON(t, body, &got)

	if got.Account.Email != "newuser@example.com" {
		t.Fatalf("email = %q, want normalized email", got.Account.Email)
	}

	if got.Account.RoleID != account.DefaultRegisteredRoleID {
		t.Fatalf("role_id = %q, want %q", got.Account.RoleID, account.DefaultRegisteredRoleID)
	}

	stored, err := fixture.accounts.GetByEmail(context.Background(), "newuser@example.com")
	if err != nil {
		t.Fatalf("stored account lookup: %v", err)
	}

	if stored.Password == "correct horse" {
		t.Fatal("stored password must be a bcrypt hash, not plaintext")
	}

	if err = bcrypt.CompareHashAndPassword([]byte(stored.Password), []byte("correct horse")); err != nil {
		t.Fatalf("stored hash does not match password: %v", err)
	}
}

func TestRegisterWithAllowlistedEmailGrantsSuperadmin(t *testing.T) {
	fixture := newAuthTestFixture(t)
	fixture.handler.SetSuperadminEmails([]string{"Boss@Example.com"})

	resp, body := authPostJSON(t, fixture.app, "/api/v1/auth/register", dto.RegisterRequest{
		Email:           "boss@example.com",
		Password:        "correct horse",
		ConfirmPassword: "correct horse",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got dto.RegisterResponse
	decodeJSON(t, body, &got)

	if got.Account.RoleID != account.RoleIDSuperadmin {
		t.Fatalf("role_id = %q, want %q (allowlisted email)", got.Account.RoleID, account.RoleIDSuperadmin)
	}
}

func TestLoginPromotesAllowlistedExistingAccountToSuperadmin(t *testing.T) {
	fixture := newAuthTestFixture(t)
	fixture.seedAccount(t, "boss@example.com", "correct horse", account.DefaultRegisteredRoleID, nil)
	fixture.handler.SetSuperadminEmails([]string{"boss@example.com"})

	resp, body := authPostJSON(t, fixture.app, "/api/v1/auth/login", dto.LoginRequest{
		Email:    "boss@example.com",
		Password: "correct horse",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	stored, err := fixture.accounts.GetByEmail(context.Background(), "boss@example.com")
	if err != nil {
		t.Fatalf("stored account lookup: %v", err)
	}

	if stored.RoleID != account.RoleIDSuperadmin {
		t.Fatalf("role_id = %q, want %q after login promotion", stored.RoleID, account.RoleIDSuperadmin)
	}
}

func TestLoginIssuesJWTWithResolvedRoleScopes(t *testing.T) {
	fixture := newAuthTestFixture(t)
	acc := fixture.seedAccount(
		t,
		"author@example.com",
		"correct horse",
		account.DefaultRegisteredRoleID,
		[]string{"write:own:/api/v1/wiki/proposals/drafts"},
	)

	resp, body := authPostJSON(t, fixture.app, "/api/v1/auth/login", dto.LoginRequest{
		Email:    " AUTHOR@example.com ",
		Password: "correct horse",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got dto.LoginResponse
	decodeJSON(t, body, &got)

	if got.Account.ID != acc.ID {
		t.Fatalf("account id = %q, want %q", got.Account.ID, acc.ID)
	}

	claims, err := middlewares.ParseEmailJWT(authTestJWTSecret, middlewares.JWTIssuer, middlewares.JWTAudienceEmail, got.Token)
	if err != nil {
		t.Fatalf("ParseEmailJWT() error = %v", err)
	}

	if claims.AccountID != acc.ID {
		t.Fatalf("claim account_id = %q, want %q", claims.AccountID, acc.ID)
	}

	if claims.RoleID != account.DefaultRegisteredRoleID {
		t.Fatalf("claim role_id = %q, want %q", claims.RoleID, account.DefaultRegisteredRoleID)
	}

	if !authContains(claims.Scopes, "write:own:/api/v1/wiki/proposals") {
		t.Fatalf("token scopes = %v, missing role scope", claims.Scopes)
	}

	if !authContains(claims.Scopes, "write:own:/api/v1/wiki/proposals/drafts") {
		t.Fatalf("token scopes = %v, missing account extra scope", claims.Scopes)
	}

	if !authContains(claims.Capabilities, "wiki-propose") {
		t.Fatalf("token capabilities = %v, missing role capability", claims.Capabilities)
	}
}

func TestLoginRejectsWrongPassword(t *testing.T) {
	fixture := newAuthTestFixture(t)
	fixture.seedAccount(t, "author@example.com", "correct horse", account.DefaultRegisteredRoleID, nil)

	resp, body := authPostJSON(t, fixture.app, "/api/v1/auth/login", dto.LoginRequest{
		Email:    "author@example.com",
		Password: "wrong password",
	})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusUnauthorized, body)
	}
}

func TestLoginFailsWhenRoleCannotBeResolved(t *testing.T) {
	fixture := newAuthTestFixture(t)
	fixture.seedAccount(t, "author@example.com", "correct horse", "missing-role", nil)

	resp, body := authPostJSON(t, fixture.app, "/api/v1/auth/login", dto.LoginRequest{
		Email:    "author@example.com",
		Password: "correct horse",
	})
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusInternalServerError, body)
	}
}

func TestMeReturnsAuthenticatedClaims(t *testing.T) {
	fixture := newAuthTestFixture(t)
	acc := fixture.seedAccount(t, "author@example.com", "correct horse", account.DefaultRegisteredRoleID, nil)

	loginResp, loginBody := authPostJSON(t, fixture.app, "/api/v1/auth/login", dto.LoginRequest{
		Email:    "author@example.com",
		Password: "correct horse",
	})
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, want %d; body = %s", loginResp.StatusCode, http.StatusOK, loginBody)
	}

	var login dto.LoginResponse
	decodeJSON(t, loginBody, &login)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+login.Token)

	resp, err := fixture.app.Test(req)
	if err != nil {
		t.Fatalf("app.Test() error = %v", err)
	}

	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var me dto.MeResponse
	decodeJSON(t, body, &me)

	if me.ID != acc.ID {
		t.Fatalf("me id = %q, want %q", me.ID, acc.ID)
	}

	if me.Email != acc.Email {
		t.Fatalf("me email = %q, want %q", me.Email, acc.Email)
	}

	if !authContains(me.Scopes, "write:own:/api/v1/wiki/proposals") {
		t.Fatalf("me scopes = %v, missing role scope", me.Scopes)
	}

	unauthReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	unauthResp, err := fixture.app.Test(unauthReq)
	if err != nil {
		t.Fatalf("app.Test() error = %v", err)
	}

	if unauthResp.StatusCode != http.StatusUnauthorized {
		body := readBody(t, unauthResp)
		t.Fatalf("unauth status = %d, want %d; body = %s", unauthResp.StatusCode, http.StatusUnauthorized, body)
	}
}

func TestChangePasswordUpdatesAuthenticatedAccountPassword(t *testing.T) {
	fixture := newAuthTestFixture(t)
	fixture.seedAccount(t, "author@example.com", "old secret", account.DefaultRegisteredRoleID, nil)

	loginResp, loginBody := authPostJSON(t, fixture.app, "/api/v1/auth/login", dto.LoginRequest{
		Email:    "author@example.com",
		Password: "old secret",
	})
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, want %d; body = %s", loginResp.StatusCode, http.StatusOK, loginBody)
	}

	var login dto.LoginResponse
	decodeJSON(t, loginBody, &login)

	resp, body := authPatchJSON(t, fixture.app, "/api/v1/auth/password", login.Token, dto.ChangePasswordRequest{
		CurrentPassword: "old secret",
		NewPassword:     "new secret",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("change password status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	oldLoginResp, oldLoginBody := authPostJSON(t, fixture.app, "/api/v1/auth/login", dto.LoginRequest{
		Email:    "author@example.com",
		Password: "old secret",
	})
	if oldLoginResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old password login status = %d, want %d; body = %s", oldLoginResp.StatusCode, http.StatusUnauthorized, oldLoginBody)
	}

	newLoginResp, newLoginBody := authPostJSON(t, fixture.app, "/api/v1/auth/login", dto.LoginRequest{
		Email:    "author@example.com",
		Password: "new secret",
	})
	if newLoginResp.StatusCode != http.StatusOK {
		t.Fatalf("new password login status = %d, want %d; body = %s", newLoginResp.StatusCode, http.StatusOK, newLoginBody)
	}
}

func TestChangePasswordRejectsWrongCurrentPassword(t *testing.T) {
	fixture := newAuthTestFixture(t)
	fixture.seedAccount(t, "author@example.com", "old secret", account.DefaultRegisteredRoleID, nil)

	loginResp, loginBody := authPostJSON(t, fixture.app, "/api/v1/auth/login", dto.LoginRequest{
		Email:    "author@example.com",
		Password: "old secret",
	})
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, want %d; body = %s", loginResp.StatusCode, http.StatusOK, loginBody)
	}

	var login dto.LoginResponse
	decodeJSON(t, loginBody, &login)

	resp, body := authPatchJSON(t, fixture.app, "/api/v1/auth/password", login.Token, dto.ChangePasswordRequest{
		CurrentPassword: "wrong secret",
		NewPassword:     "new secret",
	})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("change password status = %d, want %d; body = %s", resp.StatusCode, http.StatusUnauthorized, body)
	}
}

func TestAuthRoutesRateLimitLoginAndRegistration(t *testing.T) {
	tests := []struct {
		name string
		path string
	}{
		{name: "register", path: "/api/v1/auth/register"},
		{name: "login", path: "/api/v1/auth/login"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newAuthTestFixture(t)

			for i := 0; i < middlewares.AuthIPMax; i++ {
				resp, body := authPostRaw(t, fixture.app, tt.path, []byte(`{}`))
				if resp.StatusCode == http.StatusTooManyRequests {
					t.Fatalf("request %d was rate limited too early; body = %s", i+1, body)
				}
			}

			resp, body := authPostRaw(t, fixture.app, tt.path, []byte(`{}`))
			if resp.StatusCode != http.StatusTooManyRequests {
				t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusTooManyRequests, body)
			}
		})
	}
}

func authPatchJSON(t *testing.T, app *fiber.App, path, token string, body interface{}) (*http.Response, []byte) {
	t.Helper()

	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}

	req := httptest.NewRequest(http.MethodPatch, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test() error = %v", err)
	}

	return resp, readBody(t, resp)
}

func authPostJSON(t *testing.T, app *fiber.App, path string, body interface{}) (*http.Response, []byte) {
	t.Helper()

	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}

	return authPostRaw(t, app, path, raw)
}

func authPostRaw(t *testing.T, app *fiber.App, path string, body []byte) (*http.Response, []byte) {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test() error = %v", err)
	}

	return resp, readBody(t, resp)
}

func readBody(t *testing.T, resp *http.Response) []byte {
	t.Helper()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("io.ReadAll() error = %v", err)
	}

	if err = resp.Body.Close(); err != nil && !errors.Is(err, http.ErrBodyReadAfterClose) {
		t.Fatalf("resp.Body.Close() error = %v", err)
	}

	return body
}

func decodeJSON(t *testing.T, body []byte, target interface{}) {
	t.Helper()

	if err := json.Unmarshal(body, target); err != nil {
		t.Fatalf("json.Unmarshal(%s) error = %v", body, err)
	}
}

func authContains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}

	return false
}
