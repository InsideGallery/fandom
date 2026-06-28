package handlers

import (
	"errors"
	"strings"
	"time"

	wiki "github.com/InsideGallery/fandom/internal"
	"github.com/InsideGallery/fandom/internal/domain/account"
	domainaudit "github.com/InsideGallery/fandom/internal/domain/audit"
	domaingraph "github.com/InsideGallery/fandom/internal/domain/graph"
	domainnotification "github.com/InsideGallery/fandom/internal/domain/notification"
	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	domainproposal "github.com/InsideGallery/fandom/internal/domain/proposal"
	domainwatch "github.com/InsideGallery/fandom/internal/domain/watch"
	"github.com/InsideGallery/fandom/internal/email"
	"github.com/InsideGallery/fandom/pkg/middlewares"
	"github.com/gofiber/fiber/v3"
)

type Handler struct {
	app                 *fiber.App
	accountService      *account.AccountService
	pageService         *domainpage.Service
	graphService        *domaingraph.Service
	proposalService     *domainproposal.Service
	auditService        *domainaudit.Service
	watchService        *domainwatch.Service
	notificationService *domainnotification.Service
	objectStore         mediaObjectStore
	emailSender         email.Sender
	jwtSecret           string
	jwtIssuer           string
	jwtAudience         string
	jwtTTL              time.Duration
	corsOrigins         []string
	publicBaseURL       string
	mainPageSlug        string
	mainPageTransKey    string
	siteTitle           string
	superadminEmails    map[string]struct{}
	rateDefaultMax      int
	rateDefaultWindow   time.Duration
	rateAuthMax         int
	rateAuthWindow      time.Duration
	rateProposalMax     int
	rateProposalWindow  time.Duration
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
	}
}

func (h *Handler) SetProposalService(proposalService *domainproposal.Service) {
	if h == nil {
		return
	}

	h.proposalService = proposalService
}

func (h *Handler) SetAuditService(auditService *domainaudit.Service) {
	if h == nil {
		return
	}

	h.auditService = auditService
}

func (h *Handler) SetWatchService(watchService *domainwatch.Service) {
	if h == nil {
		return
	}

	h.watchService = watchService
}

func (h *Handler) SetNotificationService(notificationService *domainnotification.Service) {
	if h == nil {
		return
	}

	h.notificationService = notificationService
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

func (h *Handler) SetEmailSender(sender email.Sender) {
	if h == nil {
		return
	}

	h.emailSender = sender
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

func (h *Handler) SetMainPageTranslationKey(key string) {
	if h == nil {
		return
	}

	h.mainPageTransKey = strings.TrimSpace(key)
}

// SetSuperadminEmails registers the superadmin allowlist. An account whose
// (normalized) email is listed is granted the superadmin role on register/login.
func (h *Handler) SetSuperadminEmails(emails []string) {
	if h == nil {
		return
	}

	set := make(map[string]struct{}, len(emails))
	for _, email := range emails {
		normalized := account.NormalizeEmail(email)
		if normalized != "" {
			set[normalized] = struct{}{}
		}
	}

	h.superadminEmails = set
}

// isSuperadminEmail reports whether a normalized email is on the superadmin allowlist.
func (h *Handler) isSuperadminEmail(email string) bool {
	if h == nil || len(h.superadminEmails) == 0 {
		return false
	}

	_, ok := h.superadminEmails[account.NormalizeEmail(email)]

	return ok
}

func (h *Handler) SetJWTIssuer(issuer string) {
	if h == nil {
		return
	}

	h.jwtIssuer = strings.TrimSpace(issuer)
}

func (h *Handler) SetJWTAudience(audience string) {
	if h == nil {
		return
	}

	h.jwtAudience = strings.TrimSpace(audience)
}

func (h *Handler) SetJWTTTL(ttl time.Duration) {
	if h == nil {
		return
	}

	h.jwtTTL = ttl
}

func (h *Handler) SetCORSOrigins(origins []string) {
	if h == nil {
		return
	}

	h.corsOrigins = origins
}

func (h *Handler) SetRateLimits(
	defaultMax int,
	defaultWindow time.Duration,
	authMax int,
	authWindow time.Duration,
	proposalMax int,
	proposalWindow time.Duration,
) {
	if h == nil {
		return
	}

	h.rateDefaultMax = defaultMax
	h.rateDefaultWindow = defaultWindow
	h.rateAuthMax = authMax
	h.rateAuthWindow = authWindow
	h.rateProposalMax = proposalMax
	h.rateProposalWindow = proposalWindow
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

	if h.publicBaseURL == "" {
		return errors.New("public base URL is required")
	}

	// Apply defaults for unconfigured operational values.
	if h.jwtIssuer == "" {
		h.jwtIssuer = middlewares.JWTIssuer
	}

	if h.jwtAudience == "" {
		h.jwtAudience = middlewares.JWTAudienceEmail
	}

	if h.jwtTTL == 0 {
		h.jwtTTL = middlewares.EmailTokenDuration
	}

	if h.rateDefaultMax == 0 {
		h.rateDefaultMax = middlewares.DefaultIPMax
	}

	if h.rateDefaultWindow == 0 {
		h.rateDefaultWindow = middlewares.DefaultIPWindow
	}

	if h.rateAuthMax == 0 {
		h.rateAuthMax = middlewares.AuthIPMax
	}

	if h.rateAuthWindow == 0 {
		h.rateAuthWindow = middlewares.AuthIPWindow
	}

	if h.rateProposalMax == 0 {
		h.rateProposalMax = middlewares.ProposalIPMax
	}

	if h.rateProposalWindow == 0 {
		h.rateProposalWindow = middlewares.ProposalIPWindow
	}

	h.useGlobalMiddleware()

	api := h.app.Group("/api/v1")

	wikiRoutes := newWikiRouteGroups(h.app.Group(wiki.WikiAPIPrefix), h.jwtSecret, h.jwtIssuer, h.jwtAudience)
	wikiRoutes.Public.Get("/site", h.GetSiteInfo)

	if h.graphService != nil {
		wikiRoutes.Public.Get("/graph", h.GetWikiGraph)
		wikiRoutes.Public.Get("/:lang/pages/:slug/graph", h.GetPageGraph)
		wikiRoutes.Public.Get("/reports/:kind", h.GetReport)
	}

	if h.pageService != nil {
		wikiRoutes.Public.Get("/stats", h.GetStats)
		wikiRoutes.Public.Get("/recent-changes", h.GetRecentChanges)
		wikiRoutes.Public.Get("/:lang/pages", h.ListPages)
		wikiRoutes.Public.Get("/:lang/random", h.RandomPage)
		wikiRoutes.Public.Get("/:lang/pages/:slug/revisions", h.ListRevisions)
		wikiRoutes.Public.Get("/:lang/pages/:slug/info", h.GetPageInfo)
		wikiRoutes.Public.Get("/:lang/pages/:slug", h.GetPage)
		wikiRoutes.Public.Get("/revisions/:id", h.GetRevision)
		wikiRoutes.Public.Get("/:lang/search", h.SearchPages)
		wikiRoutes.Public.Get("/:lang/categories", h.ListCategories)
		wikiRoutes.Public.Get("/:lang/categories/:name", h.ListPagesByCategory)
	}

	if h.proposalService != nil {
		proposalSubmitRateLimit := middlewares.NewIPRateLimiter(h.rateProposalMax, h.rateProposalWindow)

		wikiRoutes.Proposals.Post("/", proposalSubmitRateLimit, h.CreateProposal)
		wikiRoutes.Moderation.Get("/proposals", h.ListPendingProposals)
		wikiRoutes.Moderation.Get("/proposals/:id/diff", h.GetProposalDiff)
		wikiRoutes.Moderation.Post("/proposals/:id/approve", h.ApproveProposal)
		wikiRoutes.Moderation.Post("/proposals/:id/reject", h.RejectProposal)
	}

	if h.auditService != nil {
		wikiRoutes.Moderation.Get("/audit", h.GetAuditLog)
	}

	if h.watchService != nil {
		watchesGroup := wikiRoutes.Public.Group("/watches", append([]any{noStore}, newWikiWriteScopeChain(h.jwtSecret, h.jwtIssuer, h.jwtAudience)...)...)
		watchesGroup.Post("/", h.FollowPage)
		watchesGroup.Delete("/:page_id", h.UnfollowPage)
		watchesGroup.Get("/", h.ListWatches)
	}

	if h.notificationService != nil {
		notifGroup := wikiRoutes.Public.Group("/notifications", append([]any{noStore}, newWikiWriteScopeChain(h.jwtSecret, h.jwtIssuer, h.jwtAudience)...)...)
		notifGroup.Get("/", h.GetNotifications)
		notifGroup.Post("/read-all", h.MarkAllNotificationsRead)
		notifGroup.Post("/:id/read", h.MarkNotificationRead)
	}

	wikiRoutes.Moderation.Post("/media", h.UploadMedia)
	wikiRoutes.Moderation.Delete("/media", h.DeleteMedia)

	superadminOnly := requireSuperadmin()
	wikiRoutes.Admin.Get("/users", superadminOnly, h.AdminListUsers)
	wikiRoutes.Admin.Patch("/users/:id/role", superadminOnly, h.AdminUpdateUserRole)
	wikiRoutes.Admin.Patch("/users/:id/scopes", superadminOnly, h.AdminSetUserExtraScopes)

	// /feed.atom is a root (non-API) route; register before RegisterSPA so the SPA catch-all
	// does not swallow it (§5.6). Gated on pageService matching the other page routes.
	if h.pageService != nil {
		h.app.Get("/feed.atom", h.GetAtomFeed)
	}

	authGroup := api.Group("/auth", noStore)
	authRateLimit := middlewares.NewIPRateLimiter(h.rateAuthMax, h.rateAuthWindow)

	authGroup.Post("/register", authRateLimit, h.Register)
	authGroup.Post("/login", authRateLimit, h.Login)
	authGroup.Get("/me", middlewares.NewEmailAuthMiddleware(h.jwtSecret, h.jwtIssuer, h.jwtAudience), h.Me)
	authGroup.Patch("/password", middlewares.NewEmailAuthMiddleware(h.jwtSecret, h.jwtIssuer, h.jwtAudience), h.ChangePassword)

	RegisterSPA(h.app)

	return nil
}
