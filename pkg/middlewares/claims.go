package middlewares

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	AuthStateUnauthorized uint8 = 0
	AuthStateNeedPasskey  uint8 = 1
	AuthStateAuthorized   uint8 = 2

	RoleGuest   uint8 = 0 // allow to read basic information
	RoleUser    uint8 = 1 // allow to validate and read provenance
	RoleOwner   uint8 = 2 // allow to update configs of art
	RoleArtist  uint8 = 3 // allow to change all details of art
	RoleBuyer   uint8 = 4 // allow to change all details of art
	RoleGallery uint8 = 5 // allow to read full provenance for any artwork

	// JWTIssuer identifies the platform as the token issuer.
	JWTIssuer = "inside.gallery"

	// JWTAudienceNFC identifies cookie-based tokens from NFC card scans.
	JWTAudienceNFC = "nfc.inside.gallery"

	// JWTAudienceEmail identifies Bearer tokens from email/password login.
	JWTAudienceEmail = "dashboard.inside.gallery"

	// JWTAudienceArt identifies Bearer tokens scoped to a specific artwork via challenge-response.
	JWTAudienceArt = "art.inside.gallery"

	// EmailTokenDuration is the lifetime for email Bearer JWTs (reduced from 24h).
	EmailTokenDuration = 8 * time.Hour
)

type AuthClaim struct {
	jwt.RegisteredClaims

	Role        uint8
	UUID        string
	UserID      string
	State       uint8
	IsPassport  bool
	Nonce       string `json:"nonce,omitempty"`
	ArtworkUUID string `json:"artwork_uuid,omitempty"`
	ChallengeID string `json:"challenge_id,omitempty"`
}
