package handlers

import (
	"embed"
	"io/fs"
	"strings"

	"github.com/InsideGallery/fandom/pkg/middlewares"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/static"
)

//go:embed dist
var embeddedSPADist embed.FS

var (
	spaFiles         = mustSubFS(embeddedSPADist, "dist")
	spaStaticHandler = static.New(".", static.Config{
		FS:              spaFiles,
		Compress:        true,
		NotFoundHandler: serveSPAIndex,
	})
)

func RegisterSPA(app *fiber.App) {
	if app == nil {
		return
	}

	spaHandler := func(c fiber.Ctx) error {
		if isAPIPath(c.Path()) {
			return c.Next()
		}

		c.Set(fiber.HeaderContentSecurityPolicy, middlewares.SPAContentSecurityPolicy)

		return spaStaticHandler(c)
	}

	app.Get("/*", spaHandler)
	app.Head("/*", spaHandler)
}

func serveSPAIndex(c fiber.Ctx) error {
	index, err := fs.ReadFile(spaFiles, "index.html")
	if err != nil {
		return err
	}

	c.Status(fiber.StatusOK)
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)

	return c.Send(index)
}

func isAPIPath(path string) bool {
	return path == "/api" || strings.HasPrefix(path, "/api/")
}

func mustSubFS(source fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(source, dir)
	if err != nil {
		panic(err)
	}

	return sub
}
