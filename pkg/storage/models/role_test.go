package models

import "testing"

func TestRoleValidate(t *testing.T) {
	tests := []struct {
		name    string
		role    Role
		wantErr bool
	}{
		{
			name:    "valid role",
			role:    Role{ID: "test", Name: "test-role", Scopes: []string{"read:own:/v1/dashboard/*"}},
			wantErr: false,
		},
		{
			name:    "missing name",
			role:    Role{ID: "test"},
			wantErr: true,
		},
		{
			name:    "empty scopes allowed",
			role:    Role{ID: "test", Name: "empty-scopes"},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.role.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestPredefinedRoles(t *testing.T) {
	roles := PredefinedRoles()

	if len(roles) != 4 {
		t.Fatalf("expected 4 predefined roles, got %d", len(roles))
	}

	expectedIDs := map[string]bool{
		RoleIDPassportManager: false,
		RoleIDArtModerator:    false,
		RoleIDPlatformAdmin:   false,
		RoleIDSuperadmin:      false,
	}

	for _, role := range roles {
		if !role.IsSystem {
			t.Errorf("predefined role %s should be a system role", role.ID)
		}

		if role.Name == "" {
			t.Errorf("predefined role %s has empty name", role.ID)
		}

		if len(role.Scopes) == 0 {
			t.Errorf("predefined role %s has no scopes", role.ID)
		}

		if role.CreatedAt.IsZero() {
			t.Errorf("predefined role %s has zero CreatedAt", role.ID)
		}

		if err := role.Validate(); err != nil {
			t.Errorf("predefined role %s failed validation: %v", role.ID, err)
		}

		if _, ok := expectedIDs[role.ID]; !ok {
			t.Errorf("unexpected predefined role ID: %s", role.ID)
		}

		expectedIDs[role.ID] = true
	}

	for id, found := range expectedIDs {
		if !found {
			t.Errorf("expected predefined role %s not found", id)
		}
	}
}

func TestPredefinedRoleConstants(t *testing.T) {
	if RoleIDPassportManager != "passport-manager" {
		t.Errorf("RoleIDPassportManager = %s, want passport-manager", RoleIDPassportManager)
	}

	if RoleIDArtModerator != "art-moderator" {
		t.Errorf("RoleIDArtModerator = %s, want art-moderator", RoleIDArtModerator)
	}

	if RoleIDPlatformAdmin != "platform-admin" {
		t.Errorf("RoleIDPlatformAdmin = %s, want platform-admin", RoleIDPlatformAdmin)
	}

	if RoleIDSuperadmin != "superadmin" {
		t.Errorf("RoleIDSuperadmin = %s, want superadmin", RoleIDSuperadmin)
	}
}

func TestSuperadminHasWildcardScope(t *testing.T) {
	roles := PredefinedRoles()

	for _, role := range roles {
		if role.ID == RoleIDSuperadmin {
			if len(role.Scopes) != 1 || role.Scopes[0] != "*" {
				t.Errorf("superadmin should have exactly [\"*\"] scope, got %v", role.Scopes)
			}

			return
		}
	}

	t.Fatal("superadmin role not found in predefined roles")
}

func TestSuperadminHasTagWriterCapability(t *testing.T) {
	roles := PredefinedRoles()

	for _, role := range roles {
		if role.ID != RoleIDSuperadmin {
			continue
		}

		for _, capability := range role.Capabilities {
			if capability == "tag-writter" {
				return
			}
		}

		t.Fatal("superadmin role should include tag-writter capability")
	}

	t.Fatal("superadmin role not found in predefined roles")
}

func TestArtModeratorHasTagWriterCapability(t *testing.T) {
	roles := PredefinedRoles()

	for _, role := range roles {
		if role.ID != RoleIDArtModerator {
			continue
		}

		for _, capability := range role.Capabilities {
			if capability == "tag-writter" {
				return
			}
		}

		t.Fatal("art-moderator role should include tag-writter capability")
	}

	t.Fatal("art-moderator role not found in predefined roles")
}

func TestArtModeratorHasModerationAndProvisioningScopes(t *testing.T) {
	roles := PredefinedRoles()

	for _, role := range roles {
		if role.ID != RoleIDArtModerator {
			continue
		}

		hasModeration := false
		hasProvisioning := false

		for _, scope := range role.Scopes {
			if scope == "*:admin:/v1/art/admin/moderation/*" {
				hasModeration = true
			}

			if scope == "*:admin:/v1/art/provisioning/*" {
				hasProvisioning = true
			}
		}

		if !hasModeration {
			t.Fatal("art-moderator should include moderation scope")
		}

		if !hasProvisioning {
			t.Fatal("art-moderator should include provisioning scope")
		}

		return
	}

	t.Fatal("art-moderator role not found in predefined roles")
}
