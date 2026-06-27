package main

import (
	"context"
	"log/slog"
	"os"

	wiki "github.com/InsideGallery/fandom/internal"
	wikiapp "github.com/InsideGallery/fandom/internal/app"
	"github.com/gofiber/fiber/v3"

	"github.com/InsideGallery/core/app"
)

func main() {
	runtimeConfig, err := wiki.GetRuntimeConfigFromEnv()
	if err != nil {
		slog.Error("failed to parse config", "err", err)
		os.Exit(1)
	}

	cfg := runtimeConfig.Service
	httpConfig := runtimeConfig.HTTP

	app.WebMain(wiki.ServiceName, httpConfig, func(_ context.Context, fiberApp *fiber.App) error {
		return wikiapp.RunInstance(fiberApp, cfg)
	})
}
