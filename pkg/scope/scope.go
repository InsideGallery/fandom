// Package scope provides scope parsing, matching, merging, and capability
// checking for the InsideGallery RBAC authorization model.
//
// Scope format: method:ownership:path
//
//   - method:    "read", "write", or "*"
//   - ownership: "own", "admin", or "*"
//   - path:      "/v1/dashboard/profile", "/v1/admin/*", or "*"
//
// The special value "*" alone is the superadmin wildcard — equivalent to "*:*:*".
//
// This package has zero external dependencies (Go stdlib only).
package scope

import (
	"errors"
	"strings"
)

const (
	MethodRead  = "read"
	MethodWrite = "write"
	MethodAll   = "*"

	OwnershipOwn   = "own"
	OwnershipAdmin = "admin"
	OwnershipAll   = "*"

	Wildcard = "*"
)

// Scope represents a parsed scope string.
type Scope struct {
	Method    string
	Ownership string
	Path      string
}

const scopeSegments = 3

// Parse splits a scope string into its three segments.
//
//	"*"                              → {Method:"*", Ownership:"*", Path:"*"}
//	"write:own:/v1/dashboard/profile" → {Method:"write", Ownership:"own", Path:"/v1/dashboard/profile"}
func Parse(s string) (Scope, error) {
	if s == Wildcard {
		return Scope{Method: MethodAll, Ownership: OwnershipAll, Path: Wildcard}, nil
	}

	parts := strings.SplitN(s, ":", scopeSegments)
	if len(parts) != scopeSegments {
		return Scope{}, errors.New("scope must have 3 colon-separated segments: method:ownership:path")
	}

	sc := Scope{Method: parts[0], Ownership: parts[1], Path: parts[2]}

	if err := validate(sc); err != nil {
		return Scope{}, err
	}

	return sc, nil
}

// ValidateScope checks whether a scope string is syntactically valid.
func ValidateScope(s string) error {
	_, err := Parse(s)
	return err
}

// BuildScope constructs a scope string from its three segments.
func BuildScope(method, ownership, path string) string {
	return method + ":" + ownership + ":" + path
}

// Match returns true if the scope grants the given HTTP method access to the path.
// It does NOT resolve ownership — use CheckAccess for that.
func Match(s Scope, method, path string) bool {
	if !methodMatches(s.Method, method) {
		return false
	}

	return pathMatches(s.Path, path)
}

// CheckAccess scans a slice of scope strings and checks whether any grants
// the given method + path. Returns whether access is allowed and the resolved
// ownership level (most permissive wins).
//
// Ownership hierarchy: "*" = "admin" > "own".
func CheckAccess(scopes []string, method, path string) (allowed bool, ownership string) {
	best := ""

	for _, raw := range scopes {
		s, err := Parse(raw)
		if err != nil {
			continue
		}

		if !Match(s, method, path) {
			continue
		}

		allowed = true

		if ownershipRank(s.Ownership) > ownershipRank(best) {
			best = s.Ownership
		}
	}

	// Normalize "*" to "admin" for consumers.
	if best == OwnershipAll {
		best = OwnershipAdmin
	}

	return allowed, best
}

// MergeScopes concatenates two scope slices with deduplication. CheckAccess
// will resolve the most permissive match across the merged set.
func MergeScopes(base, extra []string) []string {
	if len(base) == 0 {
		return extra
	}

	if len(extra) == 0 {
		return base
	}

	seen := make(map[string]struct{}, len(base)+len(extra))
	merged := make([]string, 0, len(base)+len(extra))

	for _, s := range base {
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			merged = append(merged, s)
		}
	}

	for _, s := range extra {
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			merged = append(merged, s)
		}
	}

	return merged
}

// HasCapability returns true if the capability slice contains the given capability.
func HasCapability(capabilities []string, capability string) bool {
	for _, c := range capabilities {
		if c == capability {
			return true
		}
	}

	return false
}

// MergeCapabilities returns the union of two capability slices (deduped).
func MergeCapabilities(base, extra []string) []string {
	if len(base) == 0 {
		return extra
	}

	if len(extra) == 0 {
		return base
	}

	seen := make(map[string]struct{}, len(base)+len(extra))
	merged := make([]string, 0, len(base)+len(extra))

	for _, c := range base {
		if _, ok := seen[c]; !ok {
			seen[c] = struct{}{}
			merged = append(merged, c)
		}
	}

	for _, c := range extra {
		if _, ok := seen[c]; !ok {
			seen[c] = struct{}{}
			merged = append(merged, c)
		}
	}

	return merged
}

// validate checks the parsed scope fields.
func validate(s Scope) error {
	switch s.Method {
	case MethodRead, MethodWrite, MethodAll:
	default:
		return errors.New("method must be read, write, or *")
	}

	switch s.Ownership {
	case OwnershipOwn, OwnershipAdmin, OwnershipAll:
	default:
		return errors.New("ownership must be own, admin, or *")
	}

	if s.Path == "" {
		return errors.New("path must not be empty")
	}

	return nil
}

// methodMatches checks if the scope method covers the required method.
func methodMatches(scopeMethod, required string) bool {
	return scopeMethod == MethodAll || scopeMethod == required
}

// pathMatches checks if scopePath covers the request path.
// A trailing "/*" matches any path starting with the prefix.
func pathMatches(scopePath, requestPath string) bool {
	if scopePath == Wildcard || scopePath == requestPath {
		return true
	}

	idx := strings.Index(scopePath, "*")
	if idx < 0 {
		return false
	}

	return strings.HasPrefix(requestPath, scopePath[:idx])
}

// ownershipRank returns a numeric rank for ownership comparison.
func ownershipRank(o string) int {
	const (
		rankNone  = 0
		rankOwn   = 1
		rankAdmin = 2
	)

	switch o {
	case OwnershipOwn:
		return rankOwn
	case OwnershipAdmin, OwnershipAll:
		return rankAdmin
	default:
		return rankNone
	}
}
