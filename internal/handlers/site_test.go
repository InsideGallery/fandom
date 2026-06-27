package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/InsideGallery/fandom/internal/domain/account"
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
