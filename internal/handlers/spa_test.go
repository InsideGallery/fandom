package handlers

import (
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/InsideGallery/fandom/pkg/middlewares"
	"github.com/gofiber/fiber/v3"
)

func TestRegisterSPAServesEmbeddedAppAndFallback(t *testing.T) {
	app := fiber.New()
	app.Get("/api/ping", func(c fiber.Ctx) error {
		return c.SendStatus(fiber.StatusTeapot)
	})
	RegisterSPA(app)

	root := spaResponse(t, app, "/")
	if root.status != http.StatusOK {
		t.Fatalf("GET / status = %d, want %d", root.status, http.StatusOK)
	}
	if !strings.Contains(root.body, `<div id="root">`) {
		t.Fatalf("GET / body did not contain root element: %s", root.body)
	}

	fallback := spaResponse(t, app, "/pages/%D0%B0%D0%BA%D0%BA%D0%B0%D1%80%D0%B4%D0%B8%D0%BE%D0%BD")
	if fallback.status != http.StatusOK {
		t.Fatalf("GET nested route status = %d, want %d", fallback.status, http.StatusOK)
	}
	if !strings.Contains(fallback.body, `<div id="root">`) {
		t.Fatalf("GET nested route body did not contain root element: %s", fallback.body)
	}

	api := spaResponse(t, app, "/api/ping")
	if api.status != fiber.StatusTeapot {
		t.Fatalf("GET /api/ping status = %d, want %d", api.status, fiber.StatusTeapot)
	}

	assetPath := firstEmbeddedAsset(t)
	if assetPath != "" {
		asset := spaResponse(t, app, assetPath)
		if asset.status != http.StatusOK {
			t.Fatalf("GET %s status = %d, want %d", assetPath, asset.status, http.StatusOK)
		}
		if asset.body == "" {
			t.Fatalf("GET %s body is empty", assetPath)
		}
	}
}

func TestRegisterSPAPassesUnknownAPIRoutesThrough(t *testing.T) {
	app := fiber.New()
	RegisterSPA(app)

	response := spaResponse(t, app, "/api/missing")
	if response.status != http.StatusNotFound {
		t.Fatalf("GET /api/missing status = %d, want %d", response.status, http.StatusNotFound)
	}
}

func TestRegisterSPAOverridesStrictCSPForAppOnly(t *testing.T) {
	app := fiber.New()
	app.Use(middlewares.SecurityHeaders())
	app.Get("/api/ping", func(c fiber.Ctx) error {
		return c.SendStatus(fiber.StatusTeapot)
	})
	RegisterSPA(app)

	root := spaResponse(t, app, "/")
	if got := root.header.Get("Content-Security-Policy"); got != middlewares.SPAContentSecurityPolicy {
		t.Fatalf("GET / CSP = %q, want %q", got, middlewares.SPAContentSecurityPolicy)
	}

	assetPath := firstEmbeddedAsset(t)
	if assetPath != "" {
		asset := spaResponse(t, app, assetPath)
		if got := asset.header.Get("Content-Security-Policy"); got != middlewares.SPAContentSecurityPolicy {
			t.Fatalf("GET %s CSP = %q, want %q", assetPath, got, middlewares.SPAContentSecurityPolicy)
		}
	}

	api := spaResponse(t, app, "/api/ping")
	if got := api.header.Get("Content-Security-Policy"); got != middlewares.DefaultContentSecurityPolicy {
		t.Fatalf("GET /api/ping CSP = %q, want %q", got, middlewares.DefaultContentSecurityPolicy)
	}
}

type spaTestResponse struct {
	status int
	body   string
	header http.Header
}

func spaResponse(t *testing.T, app *fiber.App, path string) spaTestResponse {
	t.Helper()

	response, err := app.Test(httptest.NewRequest(http.MethodGet, path, http.NoBody))
	if err != nil {
		t.Fatalf("app.Test(%s) error = %v", path, err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}

	return spaTestResponse{
		status: response.StatusCode,
		body:   string(body),
		header: response.Header.Clone(),
	}
}

func firstEmbeddedAsset(t *testing.T) string {
	t.Helper()

	var assetPath string

	err := fs.WalkDir(spaFiles, ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.IsDir() || path == "index.html" || assetPath != "" {
			return nil
		}

		assetPath = "/" + path

		return nil
	})
	if err != nil {
		t.Fatalf("walk embedded SPA assets: %v", err)
	}

	return assetPath
}
