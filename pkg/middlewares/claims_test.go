package middlewares

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestAuthClaim_HardenedClaims(t *testing.T) {
	secret := []byte("test-nfc-key-0123456789abcdef")

	now := time.Now()

	claims := AuthClaim{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    JWTIssuer,
			Audience:  jwt.ClaimStrings{JWTAudienceNFC},
			ID:        uuid.NewString(),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
		},
		Role:       RoleOwner,
		UUID:       "card-uuid-123",
		UserID:     "user-456",
		IsPassport: true,
		State:      AuthStateAuthorized,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)

	tokenStr, err := token.SignedString(secret)
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}

	parsed, err := jwt.ParseWithClaims(tokenStr, &AuthClaim{}, func(token *jwt.Token) (interface{}, error) {
		return secret, nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceNFC),
	)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	result, ok := parsed.Claims.(*AuthClaim)
	if !ok {
		t.Fatal("unexpected claims type")
	}

	if result.Issuer != JWTIssuer {
		t.Errorf("issuer = %q, want %q", result.Issuer, JWTIssuer)
	}

	if len(result.Audience) != 1 || result.Audience[0] != JWTAudienceNFC {
		t.Errorf("audience = %v, want [%q]", result.Audience, JWTAudienceNFC)
	}

	if result.ID == "" {
		t.Error("jti (ID) must not be empty")
	}

	if result.UUID != "card-uuid-123" {
		t.Errorf("UUID = %q, want %q", result.UUID, "card-uuid-123")
	}

	if result.Role != RoleOwner {
		t.Errorf("role = %d, want %d", result.Role, RoleOwner)
	}
}

func TestAuthClaim_RejectsWrongIssuer(t *testing.T) {
	secret := []byte("test-key-0123456789abcdef")

	claims := AuthClaim{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "evil.example.com",
			Audience:  jwt.ClaimStrings{JWTAudienceNFC},
			ID:        uuid.NewString(),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
		Role: RoleGuest,
		UUID: "card-1",
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)

	tokenStr, err := token.SignedString(secret)
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}

	_, err = jwt.ParseWithClaims(tokenStr, &AuthClaim{}, func(token *jwt.Token) (interface{}, error) {
		return secret, nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceNFC),
	)
	if err == nil {
		t.Error("expected error for wrong issuer")
	}
}

func TestAuthClaim_RejectsWrongAudience(t *testing.T) {
	secret := []byte("test-key-0123456789abcdef")

	claims := AuthClaim{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    JWTIssuer,
			Audience:  jwt.ClaimStrings{JWTAudienceEmail},
			ID:        uuid.NewString(),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
		Role: RoleGuest,
		UUID: "card-1",
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)

	tokenStr, err := token.SignedString(secret)
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}

	_, err = jwt.ParseWithClaims(tokenStr, &AuthClaim{}, func(token *jwt.Token) (interface{}, error) {
		return secret, nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceNFC),
	)
	if err == nil {
		t.Error("expected error: email audience must not validate as NFC token")
	}
}

func TestAuthClaim_RejectsMissingHardenedClaims(t *testing.T) {
	secret := []byte("test-key-0123456789abcdef")

	claims := AuthClaim{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
		Role: RoleGuest,
		UUID: "card-1",
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)

	tokenStr, err := token.SignedString(secret)
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}

	_, err = jwt.ParseWithClaims(tokenStr, &AuthClaim{}, func(token *jwt.Token) (interface{}, error) {
		return secret, nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceNFC),
	)
	if err == nil {
		t.Error("expected error for token missing iss/aud claims")
	}
}

func TestAuthClaim_ArtScopedToken(t *testing.T) {
	secret := []byte("test-art-key-0123456789abcdef")

	now := time.Now()

	claims := AuthClaim{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    JWTIssuer,
			Audience:  jwt.ClaimStrings{JWTAudienceArt},
			ID:        uuid.NewString(),
			ExpiresAt: jwt.NewNumericDate(now.Add(8 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
		},
		Role:        RoleOwner,
		UUID:        "card-uuid-789",
		UserID:      "user-owner-123",
		IsPassport:  true,
		State:       AuthStateAuthorized,
		ArtworkUUID: "artwork-abc-def",
		ChallengeID: "challenge-sess-001",
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)

	tokenStr, err := token.SignedString(secret)
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}

	parsed, err := jwt.ParseWithClaims(tokenStr, &AuthClaim{}, func(token *jwt.Token) (interface{}, error) {
		return secret, nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceArt),
	)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	result, ok := parsed.Claims.(*AuthClaim)
	if !ok {
		t.Fatal("unexpected claims type")
	}

	if result.ArtworkUUID != "artwork-abc-def" {
		t.Errorf("ArtworkUUID = %q, want %q", result.ArtworkUUID, "artwork-abc-def")
	}

	if result.ChallengeID != "challenge-sess-001" {
		t.Errorf("ChallengeID = %q, want %q", result.ChallengeID, "challenge-sess-001")
	}

	if result.Role != RoleOwner {
		t.Errorf("role = %d, want %d", result.Role, RoleOwner)
	}

	if !result.IsPassport {
		t.Error("IsPassport should be true")
	}

	if result.UUID != "card-uuid-789" {
		t.Errorf("UUID = %q, want %q", result.UUID, "card-uuid-789")
	}
}

func TestAuthClaim_ArtScopedRejectsNFCAudience(t *testing.T) {
	secret := []byte("test-key-0123456789abcdef")

	claims := AuthClaim{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    JWTIssuer,
			Audience:  jwt.ClaimStrings{JWTAudienceArt},
			ID:        uuid.NewString(),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(8 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
		Role:        RoleOwner,
		ArtworkUUID: "artwork-123",
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)

	tokenStr, err := token.SignedString(secret)
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}

	_, err = jwt.ParseWithClaims(tokenStr, &AuthClaim{}, func(token *jwt.Token) (interface{}, error) {
		return secret, nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceNFC),
	)
	if err == nil {
		t.Error("expected error: art audience must not validate as NFC token")
	}
}

func TestAuthClaim_BackwardCompatibleWithoutArtworkUUID(t *testing.T) {
	secret := []byte("test-nfc-key-0123456789abcdef")

	now := time.Now()

	claims := AuthClaim{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    JWTIssuer,
			Audience:  jwt.ClaimStrings{JWTAudienceNFC},
			ID:        uuid.NewString(),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
		},
		Role:       RoleOwner,
		UUID:       "card-uuid-123",
		UserID:     "user-456",
		IsPassport: true,
		State:      AuthStateAuthorized,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)

	tokenStr, err := token.SignedString(secret)
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}

	parsed, err := jwt.ParseWithClaims(tokenStr, &AuthClaim{}, func(token *jwt.Token) (interface{}, error) {
		return secret, nil
	},
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudienceNFC),
	)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	result, ok := parsed.Claims.(*AuthClaim)
	if !ok {
		t.Fatal("unexpected claims type")
	}

	if result.ArtworkUUID != "" {
		t.Errorf("ArtworkUUID should be empty for legacy tokens, got %q", result.ArtworkUUID)
	}

	if result.ChallengeID != "" {
		t.Errorf("ChallengeID should be empty for legacy tokens, got %q", result.ChallengeID)
	}

	if result.Role != RoleOwner {
		t.Errorf("role = %d, want %d", result.Role, RoleOwner)
	}

	if result.UUID != "card-uuid-123" {
		t.Errorf("UUID = %q, want %q", result.UUID, "card-uuid-123")
	}
}

func TestJWTAudienceArt(t *testing.T) {
	if JWTAudienceArt != "art.inside.gallery" {
		t.Errorf("JWTAudienceArt = %q, want %q", JWTAudienceArt, "art.inside.gallery")
	}

	if JWTAudienceArt == JWTAudienceNFC {
		t.Error("art and NFC audiences must be distinct")
	}

	if JWTAudienceArt == JWTAudienceEmail {
		t.Error("art and email audiences must be distinct")
	}
}

func TestEmailTokenDuration(t *testing.T) {
	if EmailTokenDuration != 8*time.Hour {
		t.Errorf("EmailTokenDuration = %v, want 8h", EmailTokenDuration)
	}
}

func TestJWTConstants(t *testing.T) {
	if JWTIssuer != "inside.gallery" {
		t.Errorf("JWTIssuer = %q, want %q", JWTIssuer, "inside.gallery")
	}

	if JWTAudienceNFC != "nfc.inside.gallery" {
		t.Errorf("JWTAudienceNFC = %q, want %q", JWTAudienceNFC, "nfc.inside.gallery")
	}

	if JWTAudienceEmail != "dashboard.inside.gallery" {
		t.Errorf("JWTAudienceEmail = %q, want %q", JWTAudienceEmail, "dashboard.inside.gallery")
	}

	if JWTAudienceNFC == JWTAudienceEmail {
		t.Error("NFC and email audiences must be distinct")
	}
}
