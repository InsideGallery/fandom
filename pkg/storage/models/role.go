package models

import (
	"time"

	"github.com/InsideGallery/fandom/pkg/validate"
)

// Predefined role IDs for the InsideGallery RBAC system.
// These are system roles that cannot be deleted.
const (
	RoleIDPassportManager = "passport-manager"
	RoleIDArtModerator    = "art-moderator"
	RoleIDPlatformAdmin   = "platform-admin"
	RoleIDSuperadmin      = "superadmin"
)

// Role represents a named set of scopes and capabilities in the RBAC system.
// System roles (IsSystem=true) are seeded on startup and cannot be deleted.
type Role struct {
	ID           string    `json:"_id,omitempty" bson:"_id"`
	Name         string    `json:"name" bson:"name" validate:"required,max=64"`
	Scopes       []string  `json:"scopes" bson:"scopes" validate:"dive,max=256"`
	Capabilities []string  `json:"capabilities" bson:"capabilities" validate:"dive,max=128"`
	IsSystem     bool      `json:"is_system" bson:"is_system"`
	CreatedAt    time.Time `json:"created_at" bson:"created_at"`
}

// Validate validates the role struct.
func (r *Role) Validate() error {
	return validate.Struct(r)
}

// PredefinedRoles returns the system roles seeded on startup.
func PredefinedRoles() []Role {
	now := time.Now()

	return []Role{
		{
			ID:   RoleIDPassportManager,
			Name: "passport-manager",
			Scopes: []string{
				"*:admin:/v1/art/admin/passport-requests/*",
				"*:admin:/v1/art/admin/cards/*",
			},
			IsSystem:  true,
			CreatedAt: now,
		},
		{
			ID:   RoleIDArtModerator,
			Name: "art-moderator",
			Scopes: []string{
				"*:admin:/v1/art/admin/moderation/*",
				"*:admin:/v1/art/provisioning/*",
			},
			Capabilities: []string{
				"tag-writter",
			},
			IsSystem:  true,
			CreatedAt: now,
		},
		{
			ID:   RoleIDPlatformAdmin,
			Name: "platform-admin",
			Scopes: []string{
				"*:admin:/v1/art/admin/*",
				"*:admin:/v1/art/dashboard/*",
				"*:admin:/v1/art/marketplace/*",
			},
			IsSystem:  true,
			CreatedAt: now,
		},
		{
			ID:   RoleIDSuperadmin,
			Name: "superadmin",
			Scopes: []string{
				"*",
			},
			Capabilities: []string{
				"tag-writter",
			},
			IsSystem:  true,
			CreatedAt: now,
		},
	}
}
