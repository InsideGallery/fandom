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

func TestPredefinedRoleConstants(t *testing.T) {
	if RoleIDSuperadmin != "superadmin" {
		t.Errorf("RoleIDSuperadmin = %s, want superadmin", RoleIDSuperadmin)
	}
}
