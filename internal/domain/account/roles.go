package account

import (
	"time"

	wiki "github.com/InsideGallery/fandom/internal"
	"github.com/InsideGallery/fandom/pkg/storage/models"
)

const (
	RoleIDReader      = "reader"
	RoleIDContributor = "contributor"
	RoleIDModerator   = "moderator"
	RoleIDAdmin       = "admin"
	RoleIDSuperadmin  = "superadmin"

	DefaultRegisteredRoleID = RoleIDContributor

	ScopeWikiProposalsWriteOwn          = "write:own:" + wiki.WikiAPIPrefix + "/proposals"
	ScopeWikiProposalsWriteOwnNested    = "write:own:" + wiki.WikiAPIPrefix + "/proposals/*"
	ScopeWikiWatchesWriteOwn            = "write:own:" + wiki.WikiAPIPrefix + "/watches"
	ScopeWikiWatchesWriteOwnNested      = "write:own:" + wiki.WikiAPIPrefix + "/watches/*"
	ScopeWikiModerationWriteAdmin       = "write:admin:" + wiki.WikiAPIPrefix + "/moderation"
	ScopeWikiModerationWriteAdminNested = "write:admin:" + wiki.WikiAPIPrefix + "/moderation/*"
	ScopeWikiAdminWriteAdmin            = "write:admin:" + wiki.WikiAPIPrefix + "/admin"
	ScopeWikiAdminWriteAdminNested      = "write:admin:" + wiki.WikiAPIPrefix + "/admin/*"
)

// PredefinedRoles returns the canonical wiki roles seeded for the fandom service.
func PredefinedRoles() []models.Role {
	now := time.Now().UTC()

	return []models.Role{
		{
			ID:        RoleIDReader,
			Name:      RoleIDReader,
			IsSystem:  true,
			CreatedAt: now,
		},
		{
			ID:   RoleIDContributor,
			Name: RoleIDContributor,
			Scopes: []string{
				ScopeWikiProposalsWriteOwn,
				ScopeWikiProposalsWriteOwnNested,
				ScopeWikiWatchesWriteOwn,
				ScopeWikiWatchesWriteOwnNested,
			},
			IsSystem:  true,
			CreatedAt: now,
		},
		{
			ID:   RoleIDModerator,
			Name: RoleIDModerator,
			Scopes: []string{
				ScopeWikiModerationWriteAdmin,
				ScopeWikiModerationWriteAdminNested,
			},
			IsSystem:  true,
			CreatedAt: now,
		},
		{
			ID:   RoleIDAdmin,
			Name: RoleIDAdmin,
			Scopes: []string{
				ScopeWikiAdminWriteAdmin,
				ScopeWikiAdminWriteAdminNested,
			},
			IsSystem:  true,
			CreatedAt: now,
		},
		{
			ID:   RoleIDSuperadmin,
			Name: RoleIDSuperadmin,
			Scopes: []string{
				"*",
			},
			IsSystem:  true,
			CreatedAt: now,
		},
	}
}
