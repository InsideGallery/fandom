package middlewares

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "test-secret"

func TestIssueEmailJWT_HardenedClaims(t *testing.T) {
	secret := "test-secret-key"
	accountID := "acc-123"
	email := "user@example.com"
	role := "user"
	ttl := 8 * time.Hour

	tokenStr, err := IssueEmailJWT(secret, JWTIssuer, JWTAudienceEmail, accountID, email, role, "", nil, nil, ttl)
	if err != nil {
		t.Fatalf("IssueEmailJWT failed: %v", err)
	}

	token, err := jwt.ParseWithClaims(tokenStr, &AccountClaim{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceEmail),
	)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	claims, ok := token.Claims.(*AccountClaim)
	if !ok {
		t.Fatal("unexpected claims type")
	}

	if claims.Issuer != JWTIssuer {
		t.Errorf("issuer = %q, want %q", claims.Issuer, JWTIssuer)
	}

	if len(claims.Audience) != 1 || claims.Audience[0] != JWTAudienceEmail {
		t.Errorf("audience = %v, want [%q]", claims.Audience, JWTAudienceEmail)
	}

	if claims.ID == "" {
		t.Error("jti (ID) must not be empty")
	}

	if claims.AccountID != accountID {
		t.Errorf("account_id = %q, want %q", claims.AccountID, accountID)
	}

	if claims.Email != email {
		t.Errorf("email = %q, want %q", claims.Email, email)
	}

	if claims.Role != role {
		t.Errorf("role = %q, want %q", claims.Role, role)
	}

	if claims.ExpiresAt == nil {
		t.Fatal("exp must be set")
	}

	if claims.IssuedAt == nil {
		t.Fatal("iat must be set")
	}

	if claims.NotBefore == nil {
		t.Fatal("nbf must be set")
	}
}

func TestIssueEmailJWT_UniqueJTI(t *testing.T) {
	secret := testSecret

	token1, err := IssueEmailJWT(secret, JWTIssuer, JWTAudienceEmail, "a", "a@a.com", "user", "", nil, nil, time.Hour)
	if err != nil {
		t.Fatalf("IssueEmailJWT failed: %v", err)
	}

	token2, err := IssueEmailJWT(secret, JWTIssuer, JWTAudienceEmail, "a", "a@a.com", "user", "", nil, nil, time.Hour)
	if err != nil {
		t.Fatalf("IssueEmailJWT failed: %v", err)
	}

	parse := func(tokenStr string) *AccountClaim {
		tok, err := jwt.ParseWithClaims(tokenStr, &AccountClaim{}, func(token *jwt.Token) (interface{}, error) {
			return []byte(secret), nil
		})
		if err != nil {
			t.Fatalf("parse failed: %v", err)
		}

		c, _ := tok.Claims.(*AccountClaim)

		return c
	}

	c1 := parse(token1)
	c2 := parse(token2)

	if c1.ID == c2.ID {
		t.Error("jti must be unique across tokens")
	}
}

func TestEmailJWT_RejectsWrongIssuer(t *testing.T) {
	secret := testSecret

	claims := AccountClaim{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "wrong-issuer",
			Audience:  jwt.ClaimStrings{JWTAudienceEmail},
			ID:        "test-id",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
		AccountID: "acc-1",
		Email:     "x@x.com",
		Role:      "user",
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)

	tokenStr, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}

	_, err = jwt.ParseWithClaims(tokenStr, &AccountClaim{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceEmail),
	)
	if err == nil {
		t.Error("expected error for wrong issuer, got nil")
	}
}

func TestEmailJWT_RejectsWrongAudience(t *testing.T) {
	secret := testSecret

	claims := AccountClaim{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    JWTIssuer,
			Audience:  jwt.ClaimStrings{"wrong-audience"},
			ID:        "test-id",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
		AccountID: "acc-1",
		Email:     "x@x.com",
		Role:      "user",
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)

	tokenStr, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}

	_, err = jwt.ParseWithClaims(tokenStr, &AccountClaim{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceEmail),
	)
	if err == nil {
		t.Error("expected error for wrong audience, got nil")
	}
}

func TestEmailJWT_RejectsMissingClaims(t *testing.T) {
	secret := testSecret

	claims := AccountClaim{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
		AccountID: "acc-1",
		Email:     "x@x.com",
		Role:      "user",
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)

	tokenStr, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}

	_, err = jwt.ParseWithClaims(tokenStr, &AccountClaim{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceEmail),
	)
	if err == nil {
		t.Error("expected error for missing issuer/audience, got nil")
	}
}

func TestEmailJWT_RejectsNFCAudience(t *testing.T) {
	secret := testSecret

	claims := AccountClaim{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    JWTIssuer,
			Audience:  jwt.ClaimStrings{JWTAudienceNFC},
			ID:        "test-id",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
		AccountID: "acc-1",
		Email:     "x@x.com",
		Role:      "user",
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)

	tokenStr, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}

	_, err = jwt.ParseWithClaims(tokenStr, &AccountClaim{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceEmail),
	)
	if err == nil {
		t.Error("expected error: NFC audience token must not validate as email token")
	}
}

func TestIssueEmailJWT_WithScopes(t *testing.T) {
	secret := "test-secret-scopes"
	scopes := []string{"read:own:/v1/dashboard/*", "write:own:/v1/dashboard/profile"}
	capabilities := []string{"gallery-analytics", "export-provenance"}

	tokenStr, err := IssueEmailJWT(secret, JWTIssuer, JWTAudienceEmail, "acc-1", "admin@example.com", "platform-admin", "platform-admin", scopes, capabilities, time.Hour)
	if err != nil {
		t.Fatalf("IssueEmailJWT failed: %v", err)
	}

	token, err := jwt.ParseWithClaims(tokenStr, &AccountClaim{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceEmail),
	)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	claims, ok := token.Claims.(*AccountClaim)
	if !ok {
		t.Fatal("unexpected claims type")
	}

	if claims.RoleID != "platform-admin" {
		t.Errorf("role_id = %q, want %q", claims.RoleID, "platform-admin")
	}

	if len(claims.Scopes) != len(scopes) {
		t.Fatalf("scopes len = %d, want %d", len(claims.Scopes), len(scopes))
	}

	for i, s := range scopes {
		if claims.Scopes[i] != s {
			t.Errorf("scope[%d] = %q, want %q", i, claims.Scopes[i], s)
		}
	}

	if len(claims.Capabilities) != len(capabilities) {
		t.Fatalf("capabilities len = %d, want %d", len(claims.Capabilities), len(capabilities))
	}

	for i, c := range capabilities {
		if claims.Capabilities[i] != c {
			t.Errorf("capability[%d] = %q, want %q", i, claims.Capabilities[i], c)
		}
	}
}

func TestIssueEmailJWT_NilScopes(t *testing.T) {
	secret := "test-secret-nil"

	tokenStr, err := IssueEmailJWT(secret, JWTIssuer, JWTAudienceEmail, "acc-1", "user@example.com", "owner", "", nil, nil, time.Hour)
	if err != nil {
		t.Fatalf("IssueEmailJWT failed: %v", err)
	}

	token, err := jwt.ParseWithClaims(tokenStr, &AccountClaim{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceEmail),
	)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	claims, ok := token.Claims.(*AccountClaim)
	if !ok {
		t.Fatal("unexpected claims type")
	}

	if claims.Scopes != nil {
		t.Errorf("scopes = %v, want nil", claims.Scopes)
	}

	if claims.Capabilities != nil {
		t.Errorf("capabilities = %v, want nil", claims.Capabilities)
	}
}

func TestAccountClaim_BackwardCompatibility(t *testing.T) {
	secret := "test-secret-compat"

	// Simulate an old token without scopes (manually constructed).
	claims := AccountClaim{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    JWTIssuer,
			Audience:  jwt.ClaimStrings{JWTAudienceEmail},
			ID:        "old-token-id",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
		AccountID: "acc-old",
		Email:     "old@example.com",
		Role:      "admin",
		// Scopes and Capabilities intentionally not set (nil).
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)

	tokenStr, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}

	parsed, err := jwt.ParseWithClaims(tokenStr, &AccountClaim{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceEmail),
	)
	if err != nil {
		t.Fatalf("parse old token failed: %v", err)
	}

	result, ok := parsed.Claims.(*AccountClaim)
	if !ok {
		t.Fatal("unexpected claims type")
	}

	// Old token should parse fine with nil scopes.
	if result.Scopes != nil {
		t.Errorf("old token scopes = %v, want nil", result.Scopes)
	}

	if result.Capabilities != nil {
		t.Errorf("old token capabilities = %v, want nil", result.Capabilities)
	}

	// MergedScopes should return nil for old tokens (role-based fallback).
	if result.MergedScopes() != nil {
		t.Errorf("MergedScopes() = %v, want nil for old tokens", result.MergedScopes())
	}

	// Role should still be accessible.
	if result.Role != "admin" {
		t.Errorf("role = %q, want %q", result.Role, "admin")
	}
}

func TestAccountClaim_MFAVerified_RoundTrip(t *testing.T) {
	secret := "test-secret-mfa"

	claims := AccountClaim{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    JWTIssuer,
			Audience:  jwt.ClaimStrings{JWTAudienceEmail},
			ID:        "mfa-token-id",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
		AccountID:   "acc-mfa",
		Email:       "mfa@example.com",
		Role:        "admin",
		MFAVerified: true,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)

	tokenStr, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}

	parsed, err := jwt.ParseWithClaims(tokenStr, &AccountClaim{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceEmail),
	)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	result, ok := parsed.Claims.(*AccountClaim)
	if !ok {
		t.Fatal("unexpected claims type")
	}

	if !result.MFAVerified {
		t.Error("MFAVerified = false, want true")
	}
}

func TestAccountClaim_MFAVerified_DefaultFalse(t *testing.T) {
	secret := "test-secret-mfa-default"

	// Issue a standard JWT without setting MFAVerified (zero value = false).
	tokenStr, err := IssueEmailJWT(secret, JWTIssuer, JWTAudienceEmail, "acc-1", "user@example.com", "user", "", nil, nil, time.Hour)
	if err != nil {
		t.Fatalf("IssueEmailJWT failed: %v", err)
	}

	parsed, err := jwt.ParseWithClaims(tokenStr, &AccountClaim{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceEmail),
	)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	result, ok := parsed.Claims.(*AccountClaim)
	if !ok {
		t.Fatal("unexpected claims type")
	}

	if result.MFAVerified {
		t.Error("MFAVerified = true, want false for standard JWT")
	}
}

func TestAccountClaim_MFAVerified_BackwardCompatibility(t *testing.T) {
	secret := "test-secret-mfa-compat"

	// Simulate an old token that was issued before MFAVerified existed.
	claims := AccountClaim{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    JWTIssuer,
			Audience:  jwt.ClaimStrings{JWTAudienceEmail},
			ID:        "old-no-mfa-token",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
		AccountID: "acc-old",
		Email:     "old@example.com",
		Role:      "user",
		// MFAVerified intentionally not set — simulates pre-MFA token.
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)

	tokenStr, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}

	parsed, err := jwt.ParseWithClaims(tokenStr, &AccountClaim{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceEmail),
	)
	if err != nil {
		t.Fatalf("parse old token failed: %v", err)
	}

	result, ok := parsed.Claims.(*AccountClaim)
	if !ok {
		t.Fatal("unexpected claims type")
	}

	// Old token should parse fine with MFAVerified defaulting to false.
	if result.MFAVerified {
		t.Error("MFAVerified = true, want false for old token without MFA claim")
	}
}

func TestAccountClaim_MergedScopes(t *testing.T) {
	claims := &AccountClaim{
		Scopes: []string{"read:own:/v1/dashboard/*", "write:own:/v1/dashboard/profile"},
	}

	merged := claims.MergedScopes()
	if len(merged) != 2 {
		t.Fatalf("MergedScopes() len = %d, want 2", len(merged))
	}

	if merged[0] != "read:own:/v1/dashboard/*" {
		t.Errorf("MergedScopes()[0] = %q, want %q", merged[0], "read:own:/v1/dashboard/*")
	}
}

func TestAccountClaim_MergeScopesWith(t *testing.T) {
	claims := &AccountClaim{
		Scopes: []string{"read:own:/v1/dashboard/*"},
	}

	extra := []string{"write:admin:/v1/admin/*", "read:own:/v1/dashboard/*"}
	merged := claims.MergeScopesWith(extra)

	if len(merged) != 2 {
		t.Fatalf("MergeScopesWith() len = %d, want 2 (deduped)", len(merged))
	}
}

func TestAccountClaim_MergedScopes_Nil(t *testing.T) {
	claims := &AccountClaim{}

	if claims.MergedScopes() != nil {
		t.Errorf("MergedScopes() = %v, want nil for empty claims", claims.MergedScopes())
	}
}

func TestIssueEmailJWT_RoleID_RoundTrip(t *testing.T) {
	secret := "test-secret-roleid"

	tokenStr, err := IssueEmailJWT(secret, JWTIssuer, JWTAudienceEmail, "acc-1", "admin@example.com", "admin", "platform-admin", nil, nil, time.Hour)
	if err != nil {
		t.Fatalf("IssueEmailJWT failed: %v", err)
	}

	token, err := jwt.ParseWithClaims(tokenStr, &AccountClaim{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceEmail),
	)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	claims, ok := token.Claims.(*AccountClaim)
	if !ok {
		t.Fatal("unexpected claims type")
	}

	if claims.Role != "admin" {
		t.Errorf("role = %q, want %q", claims.Role, "admin")
	}

	if claims.RoleID != "platform-admin" {
		t.Errorf("role_id = %q, want %q", claims.RoleID, "platform-admin")
	}

	if claims.AccountID != "acc-1" {
		t.Errorf("account_id = %q, want %q", claims.AccountID, "acc-1")
	}
}

func TestAccountClaim_RoleID_BackwardCompatibility(t *testing.T) {
	secret := "test-secret-roleid-compat"

	// Simulate an old token without role_id.
	claims := AccountClaim{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    JWTIssuer,
			Audience:  jwt.ClaimStrings{JWTAudienceEmail},
			ID:        "old-token-no-roleid",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
		AccountID: "acc-old",
		Email:     "old@example.com",
		Role:      "owner",
		// RoleID intentionally not set — simulates pre-RBAC token.
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)

	tokenStr, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}

	parsed, err := jwt.ParseWithClaims(tokenStr, &AccountClaim{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceEmail),
	)
	if err != nil {
		t.Fatalf("parse old token failed: %v", err)
	}

	result, ok := parsed.Claims.(*AccountClaim)
	if !ok {
		t.Fatal("unexpected claims type")
	}

	if result.RoleID != "" {
		t.Errorf("old token role_id = %q, want empty", result.RoleID)
	}

	if result.Role != "owner" {
		t.Errorf("role = %q, want %q", result.Role, "owner")
	}
}

func TestIssueEmailJWT_EmptyRoleID(t *testing.T) {
	secret := "test-secret-empty-roleid"

	tokenStr, err := IssueEmailJWT(secret, JWTIssuer, JWTAudienceEmail, "acc-1", "user@example.com", "owner", "", nil, nil, time.Hour)
	if err != nil {
		t.Fatalf("IssueEmailJWT failed: %v", err)
	}

	token, err := jwt.ParseWithClaims(tokenStr, &AccountClaim{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceEmail),
	)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	claims, ok := token.Claims.(*AccountClaim)
	if !ok {
		t.Fatal("unexpected claims type")
	}

	if claims.RoleID != "" {
		t.Errorf("role_id = %q, want empty for token issued without roleID", claims.RoleID)
	}

	if claims.Role != "owner" {
		t.Errorf("role = %q, want %q", claims.Role, "owner")
	}
}
