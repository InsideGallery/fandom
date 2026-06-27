package fandom

import (
	"testing"
	"time"
)

func TestGetConfigFromEnv(t *testing.T) {
	cases := []struct {
		name                  string
		prefix                string
		env                   map[string]string
		wantTitle             string
		wantJWTSecret         string
		wantBootstrapEmail    string
		wantBootstrapPassword string
	}{
		{
			name:      "defaults",
			prefix:    "TEST_WIKI_DEFAULT",
			wantTitle: "Ackordion Wiki",
		},
		{
			name:      "custom title",
			prefix:    "TEST_WIKI_CUSTOM",
			env:       map[string]string{"TEST_WIKI_CUSTOM_SITE_TITLE": "BLACK HORIZON 1908"},
			wantTitle: "BLACK HORIZON 1908",
		},
		{
			name:   "bootstrap admin vars",
			prefix: "TEST_WIKI_BOOTSTRAP",
			env: map[string]string{
				"TEST_WIKI_BOOTSTRAP_JWT_SECRET":               "local-dev-secret",
				"TEST_WIKI_BOOTSTRAP_BOOTSTRAP_ADMIN_EMAIL":    "admin@example.test",
				"TEST_WIKI_BOOTSTRAP_BOOTSTRAP_ADMIN_PASSWORD": "correct horse",
			},
			wantTitle:             "Ackordion Wiki",
			wantJWTSecret:         "local-dev-secret",
			wantBootstrapEmail:    "admin@example.test",
			wantBootstrapPassword: "correct horse",
		},
	}

	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			for name, value := range testCase.env {
				t.Setenv(name, value)
			}

			cfg, err := GetConfigFromEnv(testCase.prefix)
			if err != nil {
				t.Fatalf("GetConfigFromEnv() error = %v", err)
			}

			if cfg.SiteTitle != testCase.wantTitle {
				t.Fatalf("SiteTitle = %q, want %q", cfg.SiteTitle, testCase.wantTitle)
			}

			if cfg.JWTSecret != testCase.wantJWTSecret {
				t.Fatalf("JWTSecret = %q, want %q", cfg.JWTSecret, testCase.wantJWTSecret)
			}

			if cfg.BootstrapAdminEmail != testCase.wantBootstrapEmail {
				t.Fatalf(
					"BootstrapAdminEmail = %q, want %q",
					cfg.BootstrapAdminEmail,
					testCase.wantBootstrapEmail,
				)
			}

			if cfg.BootstrapAdminPassword != testCase.wantBootstrapPassword {
				t.Fatalf(
					"BootstrapAdminPassword = %q, want %q",
					cfg.BootstrapAdminPassword,
					testCase.wantBootstrapPassword,
				)
			}
		})
	}
}

func TestGetConfigFromEnv_OperationalDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := GetConfigFromEnv("TEST_WIKI_OPDEFAULTS")
	if err != nil {
		t.Fatalf("GetConfigFromEnv() error = %v", err)
	}

	if cfg.JWTIssuer != "inside.gallery" {
		t.Errorf("JWTIssuer = %q, want %q", cfg.JWTIssuer, "inside.gallery")
	}

	if cfg.JWTAudience != "dashboard.inside.gallery" {
		t.Errorf("JWTAudience = %q, want %q", cfg.JWTAudience, "dashboard.inside.gallery")
	}

	if cfg.JWTTTL != 8*time.Hour {
		t.Errorf("JWTTTL = %v, want %v", cfg.JWTTTL, 8*time.Hour)
	}

	if cfg.RateDefaultMax != 100 {
		t.Errorf("RateDefaultMax = %d, want 100", cfg.RateDefaultMax)
	}

	if cfg.RateDefaultWindow != time.Minute {
		t.Errorf("RateDefaultWindow = %v, want %v", cfg.RateDefaultWindow, time.Minute)
	}

	if cfg.RateAuthMax != 20 {
		t.Errorf("RateAuthMax = %d, want 20", cfg.RateAuthMax)
	}

	if cfg.RateAuthWindow != 15*time.Minute {
		t.Errorf("RateAuthWindow = %v, want %v", cfg.RateAuthWindow, 15*time.Minute)
	}

	if cfg.RateProposalMax != 20 {
		t.Errorf("RateProposalMax = %d, want 20", cfg.RateProposalMax)
	}

	if cfg.RateProposalWindow != 15*time.Minute {
		t.Errorf("RateProposalWindow = %v, want %v", cfg.RateProposalWindow, 15*time.Minute)
	}

	if len(cfg.CORSOrigins) != 0 {
		t.Errorf("CORSOrigins = %v, want empty (no env set)", cfg.CORSOrigins)
	}

	if cfg.PublicBaseURL != "" {
		t.Errorf("PublicBaseURL = %q, want empty (no env set)", cfg.PublicBaseURL)
	}
}

func TestGetConfigFromEnv_CustomOperational(t *testing.T) {
	const prefix = "TEST_WIKI_CUSTOM_OP"

	t.Setenv("TEST_WIKI_CUSTOM_OP_JWT_ISSUER", "wiki.example.com")
	t.Setenv("TEST_WIKI_CUSTOM_OP_JWT_AUDIENCE", "dashboard.example.com")
	t.Setenv("TEST_WIKI_CUSTOM_OP_JWT_TTL", "24h")
	t.Setenv("TEST_WIKI_CUSTOM_OP_CORS_ORIGINS", "https://example.com,https://www.example.com")
	t.Setenv("TEST_WIKI_CUSTOM_OP_PUBLIC_BASE_URL", "https://wiki.example.com")
	t.Setenv("TEST_WIKI_CUSTOM_OP_RATE_DEFAULT_MAX", "50")
	t.Setenv("TEST_WIKI_CUSTOM_OP_RATE_DEFAULT_WINDOW", "30s")
	t.Setenv("TEST_WIKI_CUSTOM_OP_RATE_AUTH_MAX", "10")
	t.Setenv("TEST_WIKI_CUSTOM_OP_RATE_AUTH_WINDOW", "5m")
	t.Setenv("TEST_WIKI_CUSTOM_OP_RATE_PROPOSAL_MAX", "5")
	t.Setenv("TEST_WIKI_CUSTOM_OP_RATE_PROPOSAL_WINDOW", "10m")

	cfg, err := GetConfigFromEnv(prefix)
	if err != nil {
		t.Fatalf("GetConfigFromEnv() error = %v", err)
	}

	if cfg.JWTIssuer != "wiki.example.com" {
		t.Errorf("JWTIssuer = %q, want %q", cfg.JWTIssuer, "wiki.example.com")
	}

	if cfg.JWTAudience != "dashboard.example.com" {
		t.Errorf("JWTAudience = %q, want %q", cfg.JWTAudience, "dashboard.example.com")
	}

	if cfg.JWTTTL != 24*time.Hour {
		t.Errorf("JWTTTL = %v, want %v", cfg.JWTTTL, 24*time.Hour)
	}

	if cfg.PublicBaseURL != "https://wiki.example.com" {
		t.Errorf("PublicBaseURL = %q, want %q", cfg.PublicBaseURL, "https://wiki.example.com")
	}

	if len(cfg.CORSOrigins) != 2 {
		t.Fatalf("CORSOrigins len = %d, want 2", len(cfg.CORSOrigins))
	}

	if cfg.CORSOrigins[0] != "https://example.com" {
		t.Errorf("CORSOrigins[0] = %q, want %q", cfg.CORSOrigins[0], "https://example.com")
	}

	if cfg.CORSOrigins[1] != "https://www.example.com" {
		t.Errorf("CORSOrigins[1] = %q, want %q", cfg.CORSOrigins[1], "https://www.example.com")
	}

	if cfg.RateDefaultMax != 50 {
		t.Errorf("RateDefaultMax = %d, want 50", cfg.RateDefaultMax)
	}

	if cfg.RateDefaultWindow != 30*time.Second {
		t.Errorf("RateDefaultWindow = %v, want %v", cfg.RateDefaultWindow, 30*time.Second)
	}

	if cfg.RateAuthMax != 10 {
		t.Errorf("RateAuthMax = %d, want 10", cfg.RateAuthMax)
	}

	if cfg.RateAuthWindow != 5*time.Minute {
		t.Errorf("RateAuthWindow = %v, want %v", cfg.RateAuthWindow, 5*time.Minute)
	}

	if cfg.RateProposalMax != 5 {
		t.Errorf("RateProposalMax = %d, want 5", cfg.RateProposalMax)
	}

	if cfg.RateProposalWindow != 10*time.Minute {
		t.Errorf("RateProposalWindow = %v, want %v", cfg.RateProposalWindow, 10*time.Minute)
	}
}

func TestValidateJWTSecret(t *testing.T) {
	cases := []struct {
		name    string
		secret  string
		wantErr bool
	}{
		{
			name:    "empty",
			secret:  "",
			wantErr: true,
		},
		{
			name:    "blank",
			secret:  " \t ",
			wantErr: true,
		},
		{
			name:    "literal placeholder",
			secret:  "change-me-in-production",
			wantErr: true,
		},
		{
			name:    "placeholder prefix",
			secret:  "change-me-before-release",
			wantErr: true,
		},
		{
			name:   "valid",
			secret: "local-dev-secret",
		},
	}

	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			err := ValidateJWTSecret(testCase.secret)
			if (err != nil) != testCase.wantErr {
				t.Fatalf("ValidateJWTSecret() error = %v, wantErr %t", err, testCase.wantErr)
			}
		})
	}
}

func TestGetConfigFromEnv_SMTPDisabledByDefault(t *testing.T) {
	t.Parallel()

	cfg, err := GetConfigFromEnv("TEST_WIKI_SMTP_DEFAULT")
	if err != nil {
		t.Fatalf("GetConfigFromEnv() error = %v", err)
	}

	if cfg.SMTPEnabled() {
		t.Error("SMTPEnabled() = true, want false when WIKI_SMTP_HOST is not set")
	}
}

func TestGetConfigFromEnv_SMTPEnabled(t *testing.T) {
	const prefix = "TEST_WIKI_SMTP_SET"

	t.Setenv("TEST_WIKI_SMTP_SET_SMTP_HOST", "smtp.example.com")
	t.Setenv("TEST_WIKI_SMTP_SET_SMTP_PORT", "465")
	t.Setenv("TEST_WIKI_SMTP_SET_SMTP_USERNAME", "user@example.com")
	t.Setenv("TEST_WIKI_SMTP_SET_SMTP_FROM_EMAIL", "wiki@example.com")

	cfg, err := GetConfigFromEnv(prefix)
	if err != nil {
		t.Fatalf("GetConfigFromEnv() error = %v", err)
	}

	if !cfg.SMTPEnabled() {
		t.Error("SMTPEnabled() = false, want true when WIKI_SMTP_HOST is set")
	}

	if cfg.SMTPHost != "smtp.example.com" {
		t.Errorf("SMTPHost = %q, want %q", cfg.SMTPHost, "smtp.example.com")
	}

	if cfg.SMTPPort != 465 {
		t.Errorf("SMTPPort = %d, want 465", cfg.SMTPPort)
	}

	if cfg.SMTPUsername != "user@example.com" {
		t.Errorf("SMTPUsername = %q, want %q", cfg.SMTPUsername, "user@example.com")
	}
}

func TestGetHTTPConfigFromEnv(t *testing.T) {
	t.Setenv("TEST_APP_ADDR", ":9090")
	t.Setenv("TEST_APP_HOST", "wiki.local")
	t.Setenv("TEST_APP_SCHEME", "https")
	t.Setenv("TEST_APP_MONITOR_ADDR", ":9011")

	cfg, err := GetHTTPConfigFromEnv("TEST_APP")
	if err != nil {
		t.Fatalf("GetHTTPConfigFromEnv() error = %v", err)
	}

	if cfg.Address != ":9090" {
		t.Fatalf("Address = %q, want %q", cfg.Address, ":9090")
	}

	if cfg.Host != "wiki.local" {
		t.Fatalf("Host = %q, want %q", cfg.Host, "wiki.local")
	}

	if cfg.Scheme != "https" {
		t.Fatalf("Scheme = %q, want %q", cfg.Scheme, "https")
	}

	if cfg.MonitorAddr != ":9011" {
		t.Fatalf("MonitorAddr = %q, want %q", cfg.MonitorAddr, ":9011")
	}
}
