package handlers

import (
	"context"
	"errors"
	"strings"
	"time"

	wiki "github.com/InsideGallery/fandom/internal"
	"github.com/InsideGallery/fandom/internal/domain/account"
	domaingraph "github.com/InsideGallery/fandom/internal/domain/graph"
	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	domainproposal "github.com/InsideGallery/fandom/internal/domain/proposal"
	"github.com/InsideGallery/fandom/pkg/middlewares"
	"github.com/gofiber/fiber/v3"
)

const (
	proposalSubmitIPMax    = 20
	proposalSubmitIPWindow = 15 * time.Minute
)

type Handler struct {
	app                *fiber.App
	accountService     *account.AccountService
	pageService        *domainpage.Service
	graphService       *domaingraph.Service
	proposalService    *domainproposal.Service
	objectStore        mediaObjectStore
	confirmationSender emailConfirmationSender
	jwtSecret          string
	publicBaseURL      string
	mainPageSlug       string
	siteTitle          string
}

type emailConfirmationSender interface {
	SendEmailConfirmation(ctx context.Context, to, confirmationURL string) error
}

func New(
	app *fiber.App,
	accountService *account.AccountService,
	jwtSecret string,
	pageService ...*domainpage.Service,
) *Handler {
	var pages *domainpage.Service
	if len(pageService) > 0 {
		pages = pageService[0]
	}

	return &Handler{
		app:            app,
		accountService: accountService,
		pageService:    pages,
		jwtSecret:      strings.TrimSpace(jwtSecret),
		publicBaseURL:  "http://localhost:8080",
	}
}

func (h *Handler) SetProposalService(proposalService *domainproposal.Service) {
	if h == nil {
		return
	}

	h.proposalService = proposalService
}

func (h *Handler) SetGraphService(graphService *domaingraph.Service) {
	if h == nil {
		return
	}

	h.graphService = graphService
}

func (h *Handler) SetObjectStore(objectStore mediaObjectStore) {
	if h == nil {
		return
	}

	h.objectStore = objectStore
}

func (h *Handler) SetEmailConfirmationSender(sender emailConfirmationSender) {
	if h == nil {
		return
	}

	h.confirmationSender = sender
}

func (h *Handler) SetPublicBaseURL(baseURL string) {
	if h == nil {
		return
	}

	h.publicBaseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
}

func (h *Handler) SetMainPageSlug(slug string) {
	if h == nil {
		return
	}

	h.mainPageSlug = strings.TrimSpace(slug)
}

func (h *Handler) SetSiteTitle(title string) {
	if h == nil {
		return
	}

	h.siteTitle = strings.TrimSpace(title)
}

func (h *Handler) InitRoutes() error {
	if h == nil {
		return errors.New("handler is required")
	}

	if h.app == nil {
		return errors.New("fiber app is required")
	}

	if h.accountService == nil {
		return errors.New("account service is required")
	}

	if err := wiki.ValidateJWTSecret(h.jwtSecret); err != nil {
		return err
	}

	h.useGlobalMiddleware()

	api := h.app.Group("/api/v1")

	wikiRoutes := newWikiRouteGroups(api, h.jwtSecret)
	wikiRoutes.Public.Get("/site", h.GetSiteInfo)

	if h.graphService != nil {
		wikiRoutes.Public.Get("/graph", h.GetWikiGraph)
		wikiRoutes.Public.Get("/:lang/pages/:slug/graph", h.GetPageGraph)
	}

	if h.pageService != nil {
		wikiRoutes.Public.Get("/:lang/pages", h.ListPages)
		wikiRoutes.Public.Get("/:lang/pages/:slug/revisions", h.ListRevisions)
		wikiRoutes.Public.Get("/:lang/pages/:slug", h.GetPage)
		wikiRoutes.Public.Get("/revisions/:id", h.GetRevision)
		wikiRoutes.Public.Get("/:lang/search", h.SearchPages)
		wikiRoutes.Public.Get("/:lang/categories", h.ListCategories)
		wikiRoutes.Public.Get("/:lang/categories/:name", h.ListPagesByCategory)
	}

	if h.proposalService != nil {
		proposalSubmitRateLimit := middlewares.NewIPRateLimiter(proposalSubmitIPMax, proposalSubmitIPWindow)

		wikiRoutes.Proposals.Post("/", proposalSubmitRateLimit, h.CreateProposal)
		wikiRoutes.Moderation.Get("/proposals", h.ListPendingProposals)
		wikiRoutes.Moderation.Get("/proposals/:id/diff", h.GetProposalDiff)
		wikiRoutes.Moderation.Post("/proposals/:id/approve", h.ApproveProposal)
		wikiRoutes.Moderation.Post("/proposals/:id/reject", h.RejectProposal)
	}

	wikiRoutes.Moderation.Post("/media", h.UploadMedia)
	wikiRoutes.Moderation.Delete("/media", h.DeleteMedia)

	wikiRoutes.Admin.Get("/users", h.AdminListUsers)
	wikiRoutes.Admin.Patch("/users/:id/role", h.AdminUpdateUserRole)
	wikiRoutes.Admin.Patch("/users/:id/scopes", h.AdminSetUserExtraScopes)

	authGroup := api.Group("/auth", noStore)
	authRateLimit := middlewares.NewIPRateLimiter(middlewares.AuthIPMax, middlewares.AuthIPWindow)

	authGroup.Post("/register", authRateLimit, h.Register)
	authGroup.Post("/login", authRateLimit, h.Login)
	// Email confirmation is deferred for local testing. Re-enable with h.ConfirmEmail later.
	// authGroup.Get("/confirm", h.ConfirmEmail)
	authGroup.Get("/me", middlewares.NewEmailAuthMiddleware(h.jwtSecret), h.Me)
	authGroup.Patch("/password", middlewares.NewEmailAuthMiddleware(h.jwtSecret), h.ChangePassword)

	RegisterSPA(h.app)

	return nil
}
