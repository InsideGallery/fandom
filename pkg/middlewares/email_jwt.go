package middlewares

import (
	"fmt"
	"strings"
	"time"

	"github.com/InsideGallery/fandom/pkg/scope"
	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type AccountClaim struct {
	jwt.RegisteredClaims

	AccountID    string   `json:"account_id"`
	Email        string   `json:"email"`
	Role         string   `json:"role"`
	RoleID       string   `json:"role_id,omitempty"`
	Scopes       []string `json:"scopes,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
	MFAVerified  bool     `json:"mfa_verified,omitempty"`
}

// MergedScopes returns the complete set of scopes for this account.
// When Scopes is nil (old token without scopes), returns nil so callers
// can fall back to role-based authorization.
func (c *AccountClaim) MergedScopes() []string {
	return c.Scopes
}

// MergeScopesWith returns the union of the claim's scopes with additional scopes.
func (c *AccountClaim) MergeScopesWith(extra []string) []string {
	return scope.MergeScopes(c.Scopes, extra)
}

func IssueEmailJWT(secret, issuer, audience string, accountID, email, role, roleID string, scopes, capabilities []string, ttl time.Duration) (string, error) {
	now := time.Now()

	claims := AccountClaim{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Audience:  jwt.ClaimStrings{audience},
			ID:        uuid.NewString(),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
		},
		AccountID:    accountID,
		Email:        email,
		Role:         role,
		RoleID:       roleID,
		Scopes:       scopes,
		Capabilities: capabilities,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)

	return token.SignedString([]byte(secret))
}

func ParseEmailAuthorizationHeader(secret, issuer, audience, authHeader string) (*AccountClaim, error) {
	if authHeader == "" {
		return nil, fmt.Errorf("missing authorization header")
	}

	tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
	if tokenStr == authHeader {
		return nil, fmt.Errorf("invalid authorization format")
	}

	return ParseEmailJWT(secret, issuer, audience, tokenStr)
}

func ParseEmailJWT(secret, issuer, audience, tokenStr string) (*AccountClaim, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &AccountClaim{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}

		return []byte(secret), nil
	},
		jwt.WithIssuer(issuer),
		jwt.WithAudience(audience),
	)
	if err != nil || !token.Valid {
		return nil, fmt.Errorf("invalid or expired token")
	}

	claims, ok := token.Claims.(*AccountClaim)
	if !ok {
		return nil, fmt.Errorf("invalid token claims")
	}

	return claims, nil
}

func NewEmailAuthMiddleware(secret, issuer, audience string) fiber.Handler {
	return func(c fiber.Ctx) error {
		claims, err := ParseEmailAuthorizationHeader(secret, issuer, audience, c.Get("Authorization"))
		if err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"ok":    false,
				"error": err.Error(),
			})
		}

		c.Locals("account", claims)

		return c.Next()
	}
}

func GetAccountClaims(c fiber.Ctx) *AccountClaim {
	claims, ok := c.Locals("account").(*AccountClaim)
	if !ok {
		return nil
	}

	return claims
}
