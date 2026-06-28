package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/InsideGallery/fandom/internal/domain/account"
	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

type siteInfoEnvelope struct {
	Data  SiteInfoResponse         `json:"data"`
	Error *webserver.ErrorResponse `json:"error,omitempty"`
	Ok    bool                     `json:"ok"`
}

func TestGetSiteInfoReturnsConfiguredValues(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		mainPageSlug string
		siteTitle    string
	}{
		{
			name:         "configured main page slug and site title",
			mainPageSlug: "glavnaya",
			siteTitle:    "Ackordion Wiki",
		},
		{
			name:         "empty main page slug is returned as-is",
			mainPageSlug: "",
			siteTitle:    "Ackordion Wiki",
		},
		{
			name:         "cyrillic main page slug",
			mainPageSlug: "Главная",
			siteTitle:    "Test Wiki",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			app := fiber.New()
			accountService := account.NewAccountService(
				newAuthTestAccountRepository(),
				account.WithRoleRepository(newAuthTestRoleRepository()),
			)
			handler := New(app, accountService, authTestJWTSecret)
			handler.SetMainPageSlug(tc.mainPageSlug)
			handler.SetSiteTitle(tc.siteTitle)
			handler.SetPublicBaseURL("http://localhost:8080")

			if err := handler.InitRoutes(); err != nil {
				t.Fatalf("InitRoutes() error = %v", err)
			}

			req := httptest.NewRequest(http.MethodGet, "/api/v1/wiki/site", nil)
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("app.Test() error = %v", err)
			}

			body := readBody(t, resp)

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
			}

			var got siteInfoEnvelope
			decodeJSON(t, body, &got)

			if !got.Ok {
				t.Fatalf("ok = false, error = %#v", got.Error)
			}

			if got.Data.MainPageSlug != tc.mainPageSlug {
				t.Fatalf("main_page_slug = %q, want %q", got.Data.MainPageSlug, tc.mainPageSlug)
			}

			if got.Data.SiteTitle != tc.siteTitle {
				t.Fatalf("site_title = %q, want %q", got.Data.SiteTitle, tc.siteTitle)
			}
		})
	}
}

func TestGetSiteInfoReturnsMainPagesPerLanguage(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		transKey      string
		groupPages    []*domainpage.Page
		wantMainPages map[string]string
	}{
		{
			name:     "ru and en translations are mapped to main_pages by language",
			transKey: "main-group",
			groupPages: []*domainpage.Page{
				{ID: "ru-main", Slug: "Главная", Title: "Главная", Language: "ru", CurrentRevision: "rev-ru"},
				{ID: "en-main", Slug: "Аккардион", Title: "Аккардион", Language: "en", CurrentRevision: "rev-en"},
			},
			wantMainPages: map[string]string{"ru": "Главная", "en": "Аккардион"},
		},
		{
			name:          "no translation key → main_pages is absent",
			transKey:      "",
			groupPages:    nil,
			wantMainPages: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			app := fiber.New()
			pages := &pageHandlerPageRepository{
				bySlug: make(map[string]*domainpage.Page),
				byTranslationGroup: map[string][]*domainpage.Page{
					"main-group": tc.groupPages,
				},
			}
			revisions := &pageHandlerRevisionRepository{
				byID: make(map[string]*domainpage.PageRevision),
			}
			accountService := account.NewAccountService(
				newAuthTestAccountRepository(),
				account.WithRoleRepository(newAuthTestRoleRepository()),
			)
			pageService := domainpage.NewService(pages, revisions)
			handler := New(app, accountService, authTestJWTSecret, pageService)
			handler.SetMainPageSlug("Аккардион")
			handler.SetMainPageTranslationKey(tc.transKey)
			handler.SetSiteTitle("Test Wiki")
			handler.SetPublicBaseURL("http://localhost:8080")

			if err := handler.InitRoutes(); err != nil {
				t.Fatalf("InitRoutes() error = %v", err)
			}

			req := httptest.NewRequest(http.MethodGet, "/api/v1/wiki/site", nil)
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("app.Test() error = %v", err)
			}

			body := readBody(t, resp)

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
			}

			var got siteInfoEnvelope
			decodeJSON(t, body, &got)

			if !got.Ok {
				t.Fatalf("ok = false, error = %#v", got.Error)
			}

			if len(got.Data.MainPages) != len(tc.wantMainPages) {
				t.Fatalf("main_pages = %v, want %v", got.Data.MainPages, tc.wantMainPages)
			}

			for lang, slug := range tc.wantMainPages {
				if got.Data.MainPages[lang] != slug {
					t.Errorf("main_pages[%q] = %q, want %q", lang, got.Data.MainPages[lang], slug)
				}
			}
		})
	}
}
