package app

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/InsideGallery/fandom/internal/handlers"
	"github.com/InsideGallery/fandom/internal/repository"
	"github.com/InsideGallery/fandom/pkg/mongomigrate"
	"github.com/InsideGallery/fandom/pkg/objectstore"
	"github.com/gofiber/fiber/v3"

	"github.com/InsideGallery/core/db/mongodb"
	"github.com/InsideGallery/core/profiler"
	webserver "github.com/InsideGallery/core/server/webserver"
)

type Config = wiki.Config

const mongoShutdownTimeout = 5 * time.Second

func RunInstance(fiberApp *fiber.App, cfg *Config) error {
	if fiberApp == nil {
		return errors.New("fiber app is required")
	}

	if cfg == nil {
		return errors.New("config is required")
	}

	registerJSONErrorHandler(fiberApp)
	webserver.RegisterProbes(fiberApp)

	ctx := context.Background()

	mongoConfig, err := mongodb.GetConnectionConfigFromEnv()
	if err != nil {
		return fmt.Errorf("parse mongo config: %w", err)
	}

	mongoStore := mongodb.NewClientStore(nil)

	mongoClient, err := mongoStore.GetOrCreate(mongoConfig)
	if err != nil {
		return fmt.Errorf("connect mongodb: %w", err)
	}

	fiberApp.Hooks().OnPreShutdown(func() error {
		closeCtx, cancel := context.WithTimeout(context.Background(), mongoShutdownTimeout)
		defer cancel()

		return mongoStore.Close(closeCtx)
	})

	profiler.AddHealthCheck(func() error {
		return mongoClient.Ping(ctx, nil)
	})

	startupPolicy, err := mongomigrate.ResolveRuntimeOwnership(ctx, mongoClient, wiki.ServiceName)
	if err != nil {
		return err
	}

	accounts := repository.NewAccounts(mongoClient)
	roles := repository.NewRoles(mongoClient)
	pages := repository.NewPages(mongoClient)
	proposals := repository.NewProposals(mongoClient)
	auditRepo := repository.NewAudit(mongoClient)
	watchesRepo := repository.NewWatches(mongoClient)
	notificationsRepo := repository.NewNotifications(mongoClient)

	revisions := repository.NewRevisions(mongoClient)
	if err := mongomigrate.ApplyCompatibilityEnsureIndexes(
		ctx,
		startupPolicy,
		ensureBaselineIndexes(accounts, roles, pages, revisions, proposals, auditRepo, watchesRepo, notificationsRepo),
	); err != nil {
		return fmt.Errorf("baseline indexes: %w", err)
	}

	accountService := account.NewAccountService(accounts, account.WithRoleRepository(roles))
	if err = bootstrapSuperadmin(ctx, accountService, cfg); err != nil {
		return err
	}

	pageService := domainpage.NewService(pages, revisions)
	graphService := domaingraph.NewService(pages)
	proposalService := domainproposal.NewService(proposals, pageService)
	auditService := domainaudit.NewService(auditRepo)
	watchService := domainwatch.NewService(watchesRepo)
	notificationService := domainnotification.NewService(notificationsRepo, watchesRepo)

	objectStoreConfig, err := objectstore.GetConfigFromEnv("S3")
	if err != nil {
		return fmt.Errorf("parse object store config: %w", err)
	}

	mediaStore, err := objectstore.New(ctx, objectStoreConfig)
	if err != nil {
		return fmt.Errorf("connect object store: %w", err)
	}

	authHandler := handlers.New(fiberApp, accountService, cfg.JWTSecret, pageService)
	authHandler.SetGraphService(graphService)
	authHandler.SetProposalService(proposalService)
	authHandler.SetAuditService(auditService)
	authHandler.SetWatchService(watchService)
	authHandler.SetNotificationService(notificationService)
	authHandler.SetObjectStore(mediaStore)
	authHandler.SetPublicBaseURL(cfg.PublicBaseURL)
	authHandler.SetMainPageSlug(cfg.MainPageSlug)
	authHandler.SetSiteTitle(cfg.SiteTitle)
	authHandler.SetCORSOrigins(cfg.CORSOrigins)
	authHandler.SetJWTIssuer(cfg.JWTIssuer)
	authHandler.SetJWTAudience(cfg.JWTAudience)
	authHandler.SetJWTTTL(cfg.JWTTTL)
	authHandler.SetRateLimits(
		cfg.RateDefaultMax,
		cfg.RateDefaultWindow,
		cfg.RateAuthMax,
		cfg.RateAuthWindow,
		cfg.RateProposalMax,
		cfg.RateProposalWindow,
	)
	authHandler.SetEmailSender(email.NewSender(
		cfg.SMTPHost,
		cfg.SMTPPort,
		cfg.SMTPUsername,
		cfg.SMTPPassword,
		cfg.SMTPFromEmail,
	))

	if err := authHandler.InitRoutes(); err != nil {
		return fmt.Errorf("init auth routes: %w", err)
	}

	return nil
}

func bootstrapSuperadmin(ctx context.Context, accountService *account.AccountService, cfg *Config) error {
	if cfg == nil {
		return nil
	}

	if strings.TrimSpace(cfg.BootstrapAdminEmail) == "" || cfg.BootstrapAdminPassword == "" {
		return nil
	}

	_, err := accountService.BootstrapSuperadmin(ctx, account.BootstrapSuperadminInput{
		Email:    cfg.BootstrapAdminEmail,
		Password: cfg.BootstrapAdminPassword,
	})
	if err != nil {
		return fmt.Errorf("bootstrap superadmin: %w", err)
	}

	return nil
}

type indexEnsurer interface {
	EnsureIndexes(context.Context) error
}

func ensureBaselineIndexes(ensurers ...indexEnsurer) func(context.Context) error {
	return func(ctx context.Context) error {
		for _, ensurer := range ensurers {
			if ensurer == nil {
				continue
			}

			if err := ensurer.EnsureIndexes(ctx); err != nil {
				return err
			}
		}

		return nil
	}
}

func registerJSONErrorHandler(fiberApp *fiber.App) {
	fiberApp.Use(func(c fiber.Ctx) error {
		if err := c.Next(); err != nil {
			return webserver.ErrorHandler(c, err)
		}

		return nil
	})
}
