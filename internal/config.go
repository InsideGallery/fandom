package fandom

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/caarlos0/env/v10"

	webserver "github.com/InsideGallery/core/server/webserver"
)

const (
	EnvPrefix = "WIKI"

	ServiceName   = "fandom-wiki"
	WikiAPIPrefix = "/api/v1/wiki"
)

type Config struct {
	SiteTitle              string        `env:"_SITE_TITLE" envDefault:"Ackordion Wiki"`
	MainPageSlug           string        `env:"_MAIN_PAGE_SLUG" envDefault:"glavnaya"`
	MainPageTranslationKey string        `env:"_MAIN_PAGE_TRANSLATION_KEY" envDefault:"main-page"`
	JWTSecret              string        `env:"_JWT_SECRET" envDefault:""`
	JWTIssuer              string        `env:"_JWT_ISSUER" envDefault:"inside.gallery"`
	JWTAudience            string        `env:"_JWT_AUDIENCE" envDefault:"dashboard.inside.gallery"`
	JWTTTL                 time.Duration `env:"_JWT_TTL" envDefault:"8h"`
	PublicBaseURL          string        `env:"_PUBLIC_BASE_URL" envDefault:""`
	CORSOrigins            []string      `env:"_CORS_ORIGINS" envSeparator:","`
	// SuperadminEmails is an allowlist (comma-separated): any account whose email is
	// listed is granted the superadmin role when it registers or logs in. No password
	// is stored in env and no account is created from config — the user self-registers.
	SuperadminEmails   []string      `env:"_SUPERADMIN_EMAILS" envSeparator:","`
	SMTPHost           string        `env:"_SMTP_HOST" envDefault:""`
	SMTPPort           int           `env:"_SMTP_PORT" envDefault:"587"`
	SMTPUsername       string        `env:"_SMTP_USERNAME" envDefault:""`
	SMTPPassword       string        `env:"_SMTP_PASSWORD" envDefault:""`
	SMTPFromEmail      string        `env:"_SMTP_FROM_EMAIL" envDefault:"noreply@localhost"`
	RateDefaultMax     int           `env:"_RATE_DEFAULT_MAX" envDefault:"100"`
	RateDefaultWindow  time.Duration `env:"_RATE_DEFAULT_WINDOW" envDefault:"1m"`
	RateAuthMax        int           `env:"_RATE_AUTH_MAX" envDefault:"20"`
	RateAuthWindow     time.Duration `env:"_RATE_AUTH_WINDOW" envDefault:"15m"`
	RateProposalMax    int           `env:"_RATE_PROPOSAL_MAX" envDefault:"20"`
	RateProposalWindow time.Duration `env:"_RATE_PROPOSAL_WINDOW" envDefault:"15m"`
}

type RuntimeConfig struct {
	HTTP    *webserver.Config
	Service *Config
}

func GetRuntimeConfigFromEnv() (*RuntimeConfig, error) {
	httpConfig, err := GetHTTPConfigFromEnv(webserver.EnvPrefix)
	if err != nil {
		return nil, fmt.Errorf("parse http config: %w", err)
	}

	serviceConfig, err := GetConfigFromEnv(EnvPrefix)
	if err != nil {
		return nil, fmt.Errorf("parse wiki config: %w", err)
	}

	return &RuntimeConfig{
		HTTP:    httpConfig,
		Service: serviceConfig,
	}, nil
}

func GetHTTPConfigFromEnv(prefix string) (*webserver.Config, error) {
	return webserver.GetEnvConfig(prefix)
}

func GetConfigFromEnv(prefix string) (*Config, error) {
	cfg := new(Config)
	if err := env.ParseWithOptions(cfg, env.Options{
		Prefix: strings.ToUpper(prefix),
	}); err != nil {
		return nil, err
	}

	return cfg, nil
}

// SMTPEnabled reports whether SMTP is configured (WIKI_SMTP_HOST is set).
// Used to gate email sending without requiring SMTP for the service to boot.
func (c *Config) SMTPEnabled() bool {
	return strings.TrimSpace(c.SMTPHost) != ""
}

func ValidateJWTSecret(secret string) error {
	value := strings.TrimSpace(secret)
	if value == "" {
		return errors.New("jwt secret is required")
	}

	if strings.HasPrefix(strings.ToLower(value), "change-me") {
		return errors.New("jwt secret must not use change-me placeholder")
	}

	return nil
}
