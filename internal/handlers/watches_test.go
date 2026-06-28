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
	domainwatch "github.com/InsideGallery/fandom/internal/domain/watch"
	"github.com/InsideGallery/fandom/pkg/middlewares"
	"github.com/gofiber/fiber/v3"
)

// watchHandlerMemRepo is an in-memory implementation of domainwatch.Repository.
type watchHandlerMemRepo struct {
	watches []*domainwatch.Watch
}

func (r *watchHandlerMemRepo) Follow(_ context.Context, w *domainwatch.Watch) error {
	for _, existing := range r.watches {
		if existing.AccountID == w.AccountID && existing.PageID == w.PageID {
			return nil
		}
	}

	r.watches = append(r.watches, w)

	return nil
}

func (r *watchHandlerMemRepo) Unfollow(_ context.Context, accountID, pageID string) error {
	filtered := r.watches[:0]

	for _, w := range r.watches {
		if w.AccountID == accountID && w.PageID == pageID {
			continue
		}

		filtered = append(filtered, w)
	}

	r.watches = filtered

	return nil
}

func (r *watchHandlerMemRepo) ListByAccount(_ context.Context, accountID string, limit int) ([]*domainwatch.Watch, error) {
	var out []*domainwatch.Watch

	for _, w := range r.watches {
		if w.AccountID == accountID {
			out = append(out, w)
		}

		if len(out) >= limit {
			break
		}
	}

	return out, nil
}

func (r *watchHandlerMemRepo) IsWatching(_ context.Context, accountID, pageID string) (bool, error) {
	for _, w := range r.watches {
		if w.AccountID == accountID && w.PageID == pageID {
			return true, nil
		}
	}

	return false, nil
}

func (r *watchHandlerMemRepo) ListWatcherIDs(_ context.Context, pageID string) ([]string, error) {
	var out []string

	for _, w := range r.watches {
		if w.PageID == pageID {
			out = append(out, w.AccountID)
		}
	}

	return out, nil
}

func newWatchHandlerFixture(t *testing.T) (*fiber.App, *watchHandlerMemRepo) {
	t.Helper()

	repo := &watchHandlerMemRepo{}
	watchService := domainwatch.NewService(repo)
	accountService := account.NewAccountService(
		newAuthTestAccountRepository(),
		account.WithRoleRepository(newAuthTestRoleRepository()),
	)

	app := fiber.New()
	h := New(app, accountService, authTestJWTSecret)
	h.SetWatchService(watchService)
	h.SetPublicBaseURL("http://localhost:8080")

	if err := h.InitRoutes(); err != nil {
		t.Fatalf("InitRoutes() error = %v", err)
	}

	return app, repo
}

func watchHandlerToken(t *testing.T, roleID, accountID string) string {
	t.Helper()

	for _, role := range account.PredefinedRoles() {
		if role.ID != roleID {
			continue
		}

		token, err := middlewares.IssueEmailJWT(
			authTestJWTSecret,
			middlewares.JWTIssuer,
			middlewares.JWTAudienceEmail,
			accountID,
			accountID+"@example.com",
			roleID,
			roleID,
			role.Scopes,
			role.Capabilities,
			time.Hour,
		)
		if err != nil {
			t.Fatalf("IssueEmailJWT() error = %v", err)
		}

		return token
	}

	t.Fatalf("role %q not found", roleID)

	return ""
}

func watchDoRequest(t *testing.T, app *fiber.App, method, path, token string, body []byte) *http.Response {
	t.Helper()

	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test() error = %v", err)
	}

	return resp
}

func TestFollowPage_Anonymous_Returns401(t *testing.T) {
	t.Parallel()

	app, _ := newWatchHandlerFixture(t)
	body, _ := json.Marshal(FollowPageRequest{PageID: "page-1"})
	resp := watchDoRequest(t, app, http.MethodPost, "/api/v1/wiki/watches", "", body)

	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", resp.StatusCode)
	}
}

func TestUnfollowPage_Anonymous_Returns401(t *testing.T) {
	t.Parallel()

	app, _ := newWatchHandlerFixture(t)
	resp := watchDoRequest(t, app, http.MethodDelete, "/api/v1/wiki/watches/page-1", "", nil)

	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", resp.StatusCode)
	}
}

func TestListWatches_Anonymous_Returns401(t *testing.T) {
	t.Parallel()

	app, _ := newWatchHandlerFixture(t)
	resp := watchDoRequest(t, app, http.MethodGet, "/api/v1/wiki/watches", "", nil)

	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", resp.StatusCode)
	}
}

func TestFollowPage_Contributor_Returns200(t *testing.T) {
	t.Parallel()

	app, repo := newWatchHandlerFixture(t)
	token := watchHandlerToken(t, account.RoleIDContributor, "contributor-1")
	body, _ := json.Marshal(FollowPageRequest{PageID: "page-abc"})
	resp := watchDoRequest(t, app, http.MethodPost, "/api/v1/wiki/watches", token, body)

	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}

	found := false

	for _, w := range repo.watches {
		if w.PageID == "page-abc" && w.AccountID == "contributor-1" {
			found = true
		}
	}

	if !found {
		t.Error("expected watch entry to be persisted")
	}
}

func TestFollowPage_Idempotent(t *testing.T) {
	t.Parallel()

	app, repo := newWatchHandlerFixture(t)
	token := watchHandlerToken(t, account.RoleIDContributor, "contributor-2")
	body, _ := json.Marshal(FollowPageRequest{PageID: "page-xyz"})

	for range 3 {
		resp := watchDoRequest(t, app, http.MethodPost, "/api/v1/wiki/watches", token, body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}
	}

	count := 0

	for _, w := range repo.watches {
		if w.AccountID == "contributor-2" && w.PageID == "page-xyz" {
			count++
		}
	}

	if count != 1 {
		t.Errorf("expected exactly 1 watch entry after idempotent follows, got %d", count)
	}
}

func TestUnfollowPage_Contributor_Returns200(t *testing.T) {
	t.Parallel()

	app, repo := newWatchHandlerFixture(t)
	token := watchHandlerToken(t, account.RoleIDContributor, "contributor-3")

	// seed a watch directly
	repo.watches = append(repo.watches, &domainwatch.Watch{
		ID:        "w-1",
		AccountID: "contributor-3",
		PageID:    "page-del",
		CreatedAt: time.Now().UTC(),
	})

	resp := watchDoRequest(t, app, http.MethodDelete, "/api/v1/wiki/watches/page-del", token, nil)

	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}

	for _, w := range repo.watches {
		if w.AccountID == "contributor-3" && w.PageID == "page-del" {
			t.Error("expected watch entry to be removed")
		}
	}
}

func TestListWatches_Contributor_Returns200(t *testing.T) {
	t.Parallel()

	app, repo := newWatchHandlerFixture(t)
	token := watchHandlerToken(t, account.RoleIDContributor, "contributor-4")

	repo.watches = append(repo.watches,
		&domainwatch.Watch{ID: "w-2", AccountID: "contributor-4", PageID: "page-1", CreatedAt: time.Now().UTC()},
		&domainwatch.Watch{ID: "w-3", AccountID: "contributor-4", PageID: "page-2", CreatedAt: time.Now().UTC()},
	)

	resp := watchDoRequest(t, app, http.MethodGet, "/api/v1/wiki/watches", token, nil)

	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}

	var envelope struct {
		Data WatchedPagesListResponse `json:"data"`
		Ok   bool                     `json:"ok"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if !envelope.Ok {
		t.Error("expected ok=true")
	}

	if len(envelope.Data.Watches) != 2 {
		t.Errorf("expected 2 watches, got %d", len(envelope.Data.Watches))
	}
}
