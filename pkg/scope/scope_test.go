package scope

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		want      Scope
		wantError bool
	}{
		{
			name:  "superadmin wildcard",
			input: "*",
			want:  Scope{Method: "*", Ownership: "*", Path: "*"},
		},
		{
			name:  "explicit superadmin",
			input: "*:*:*",
			want:  Scope{Method: "*", Ownership: "*", Path: "*"},
		},
		{
			name:  "read own dashboard",
			input: "read:own:/v1/art/dashboard/*",
			want:  Scope{Method: "read", Ownership: "own", Path: "/v1/art/dashboard/*"},
		},
		{
			name:  "write own specific path",
			input: "write:own:/v1/art/dashboard/profile",
			want:  Scope{Method: "write", Ownership: "own", Path: "/v1/art/dashboard/profile"},
		},
		{
			name:  "write admin wildcard path",
			input: "write:admin:/v1/art/admin/*",
			want:  Scope{Method: "write", Ownership: "admin", Path: "/v1/art/admin/*"},
		},
		{
			name:  "all methods admin",
			input: "*:admin:/v1/art/admin/passport-requests/*",
			want:  Scope{Method: "*", Ownership: "admin", Path: "/v1/art/admin/passport-requests/*"},
		},
		{
			name:      "missing segments",
			input:     "read:own",
			wantError: true,
		},
		{
			name:      "empty string",
			input:     "",
			wantError: true,
		},
		{
			name:      "invalid method",
			input:     "patch:own:/v1/dashboard",
			wantError: true,
		},
		{
			name:      "invalid ownership",
			input:     "read:public:/v1/dashboard",
			wantError: true,
		},
		{
			name:      "empty path",
			input:     "read:own:",
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.input)
			if tt.wantError {
				if err == nil {
					t.Errorf("Parse(%q) expected error, got %+v", tt.input, got)
				}

				return
			}

			if err != nil {
				t.Fatalf("Parse(%q) unexpected error: %v", tt.input, err)
			}

			if got != tt.want {
				t.Errorf("Parse(%q) = %+v, want %+v", tt.input, got, tt.want)
			}
		})
	}
}

func TestValidateScope(t *testing.T) {
	valid := []string{
		"*",
		"*:*:*",
		"read:own:/v1/art/dashboard/*",
		"write:admin:/v1/art/admin/passport-requests/*",
		"*:admin:/v1/art/admin/*",
		"read:admin:/v1/art/provenances/*",
	}

	for _, s := range valid {
		if err := ValidateScope(s); err != nil {
			t.Errorf("ValidateScope(%q) unexpected error: %v", s, err)
		}
	}

	invalid := []string{
		"",
		"read:own",
		"bad-scope",
		"patch:own:/v1/dashboard",
		"read:public:/v1/dashboard",
	}

	for _, s := range invalid {
		if err := ValidateScope(s); err == nil {
			t.Errorf("ValidateScope(%q) expected error", s)
		}
	}
}

func TestBuildScope(t *testing.T) {
	got := BuildScope("write", "own", "/v1/art/dashboard/profile")
	want := "write:own:/v1/art/dashboard/profile"

	if got != want {
		t.Errorf("BuildScope() = %q, want %q", got, want)
	}
}

func TestMatch(t *testing.T) {
	tests := []struct {
		name   string
		scope  Scope
		method string
		path   string
		want   bool
	}{
		{
			name:   "exact match",
			scope:  Scope{Method: "write", Ownership: "own", Path: "/v1/art/dashboard/profile"},
			method: "write",
			path:   "/v1/art/dashboard/profile",
			want:   true,
		},
		{
			name:   "wildcard path",
			scope:  Scope{Method: "read", Ownership: "own", Path: "/v1/art/dashboard/*"},
			method: "read",
			path:   "/v1/art/dashboard/artworks",
			want:   true,
		},
		{
			name:   "wildcard method",
			scope:  Scope{Method: "*", Ownership: "admin", Path: "/v1/art/admin/*"},
			method: "write",
			path:   "/v1/art/admin/passport-requests",
			want:   true,
		},
		{
			name:   "superadmin matches everything",
			scope:  Scope{Method: "*", Ownership: "*", Path: "*"},
			method: "write",
			path:   "/anything/here",
			want:   true,
		},
		{
			name:   "wrong method",
			scope:  Scope{Method: "read", Ownership: "own", Path: "/v1/art/dashboard/*"},
			method: "write",
			path:   "/v1/art/dashboard/artworks",
			want:   false,
		},
		{
			name:   "wrong path",
			scope:  Scope{Method: "read", Ownership: "own", Path: "/v1/art/dashboard/*"},
			method: "read",
			path:   "/v1/art/admin/users",
			want:   false,
		},
		{
			name:   "exact path no partial match",
			scope:  Scope{Method: "read", Ownership: "own", Path: "/v1/art/dashboard/profile"},
			method: "read",
			path:   "/v1/art/dashboard/profile/edit",
			want:   false,
		},
		{
			name:   "nested admin path",
			scope:  Scope{Method: "write", Ownership: "admin", Path: "/v1/art/admin/passport-requests/*/approve"},
			method: "write",
			path:   "/v1/art/admin/passport-requests/abc123/approve",
			want:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Match(tt.scope, tt.method, tt.path)
			if got != tt.want {
				t.Errorf("Match(%+v, %q, %q) = %v, want %v", tt.scope, tt.method, tt.path, got, tt.want)
			}
		})
	}
}

func TestCheckAccess(t *testing.T) {
	tests := []struct {
		name          string
		scopes        []string
		method        string
		path          string
		wantAllowed   bool
		wantOwnership string
	}{
		{
			name:          "owner reads own dashboard",
			scopes:        []string{"read:own:/v1/art/dashboard/*"},
			method:        "read",
			path:          "/v1/art/dashboard/artworks",
			wantAllowed:   true,
			wantOwnership: "own",
		},
		{
			name:          "owner write denied on read-only scope",
			scopes:        []string{"read:own:/v1/art/dashboard/*"},
			method:        "write",
			path:          "/v1/art/dashboard/profile",
			wantAllowed:   false,
			wantOwnership: "",
		},
		{
			name:          "owner write allowed on specific route",
			scopes:        []string{"read:own:/v1/art/dashboard/*", "write:own:/v1/art/dashboard/profile"},
			method:        "write",
			path:          "/v1/art/dashboard/profile",
			wantAllowed:   true,
			wantOwnership: "own",
		},
		{
			name:          "admin gets admin ownership",
			scopes:        []string{"*:admin:/v1/art/admin/*"},
			method:        "write",
			path:          "/v1/art/admin/passport-requests",
			wantAllowed:   true,
			wantOwnership: "admin",
		},
		{
			name: "most permissive ownership wins",
			scopes: []string{
				"read:own:/v1/art/dashboard/*",
				"read:admin:/v1/art/dashboard/*",
			},
			method:        "read",
			path:          "/v1/art/dashboard/artworks",
			wantAllowed:   true,
			wantOwnership: "admin",
		},
		{
			name: "most permissive across method and ownership",
			scopes: []string{
				"read:own:/v1/art/admin/*",
				"*:admin:/v1/art/admin/*",
			},
			method:        "write",
			path:          "/v1/art/admin/users",
			wantAllowed:   true,
			wantOwnership: "admin",
		},
		{
			name:          "superadmin",
			scopes:        []string{"*"},
			method:        "write",
			path:          "/anything",
			wantAllowed:   true,
			wantOwnership: "admin",
		},
		{
			name:          "explicit superadmin",
			scopes:        []string{"*:*:*"},
			method:        "write",
			path:          "/anything",
			wantAllowed:   true,
			wantOwnership: "admin",
		},
		{
			name:          "no matching scopes",
			scopes:        []string{"read:own:/v1/art/provenances/*"},
			method:        "read",
			path:          "/v1/art/admin/users",
			wantAllowed:   false,
			wantOwnership: "",
		},
		{
			name:          "empty scopes",
			scopes:        nil,
			method:        "read",
			path:          "/v1/art/dashboard/artworks",
			wantAllowed:   false,
			wantOwnership: "",
		},
		{
			name:          "malformed scope skipped",
			scopes:        []string{"not-a-scope", "read:own:/v1/art/dashboard/*"},
			method:        "read",
			path:          "/v1/art/dashboard/artworks",
			wantAllowed:   true,
			wantOwnership: "own",
		},
		{
			name:          "ownership wildcard normalized to admin",
			scopes:        []string{"read:*:/v1/art/provenances/*"},
			method:        "read",
			path:          "/v1/art/provenances/abc123",
			wantAllowed:   true,
			wantOwnership: "admin",
		},
		{
			name:          "gallery reads all provenance",
			scopes:        []string{"read:admin:/v1/art/provenances/*", "read:admin:/v1/art/marketplace/*"},
			method:        "read",
			path:          "/v1/art/provenances/abc123",
			wantAllowed:   true,
			wantOwnership: "admin",
		},
		{
			name: "art expert limited admin",
			scopes: []string{
				"*:admin:/v1/art/admin/provenance/*",
				"read:admin:/v1/art/admin/passport-requests/*",
				"write:admin:/v1/art/admin/passport-requests/*/approve",
			},
			method:        "write",
			path:          "/v1/art/admin/provenance/verify",
			wantAllowed:   true,
			wantOwnership: "admin",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allowed, ownership := CheckAccess(tt.scopes, tt.method, tt.path)
			if allowed != tt.wantAllowed {
				t.Errorf("CheckAccess() allowed = %v, want %v", allowed, tt.wantAllowed)
			}

			if ownership != tt.wantOwnership {
				t.Errorf("CheckAccess() ownership = %q, want %q", ownership, tt.wantOwnership)
			}
		})
	}
}

func TestMergeScopes(t *testing.T) {
	role := []string{"read:own:/v1/art/dashboard/*"}
	extra := []string{"write:own:/v1/art/dashboard/profile"}

	merged := MergeScopes(role, extra)
	if len(merged) != 2 {
		t.Fatalf("expected 2 merged scopes, got %d", len(merged))
	}

	if got := MergeScopes(nil, extra); len(got) != 1 {
		t.Errorf("MergeScopes(nil, extra) length = %d, want 1", len(got))
	}

	if got := MergeScopes(role, nil); len(got) != 1 {
		t.Errorf("MergeScopes(role, nil) length = %d, want 1", len(got))
	}
}

func TestMergeScopesDeduplicates(t *testing.T) {
	a := []string{"*"}
	b := []string{"*"}

	merged := MergeScopes(a, b)
	if len(merged) != 1 {
		t.Fatalf("expected 1 deduped scope, got %d: %v", len(merged), merged)
	}

	if merged[0] != "*" {
		t.Errorf("expected '*', got %s", merged[0])
	}
}

func TestMergeScopesDeduplicatesMultiple(t *testing.T) {
	a := []string{"read:own:/v1/art/dashboard/*", "*:admin:/v1/art/admin/*"}
	b := []string{"*:admin:/v1/art/admin/*", "write:own:/v1/provenance/*"}

	merged := MergeScopes(a, b)
	if len(merged) != 3 {
		t.Fatalf("expected 3 deduped scopes, got %d: %v", len(merged), merged)
	}
}

func TestHasCapability(t *testing.T) {
	caps := []string{"gallery-analytics", "export-provenance"}

	if !HasCapability(caps, "gallery-analytics") {
		t.Error("expected gallery-analytics to be found")
	}

	if HasCapability(caps, "billing-reader") {
		t.Error("expected billing-reader to NOT be found")
	}

	if HasCapability(nil, "anything") {
		t.Error("expected nil capabilities to not match")
	}
}

func TestMergeCapabilities(t *testing.T) {
	role := []string{"gallery-analytics"}
	extra := []string{"gallery-analytics", "export-provenance"}

	merged := MergeCapabilities(role, extra)
	if len(merged) != 2 {
		t.Fatalf("expected 2 unique capabilities, got %d: %v", len(merged), merged)
	}

	if !HasCapability(merged, "gallery-analytics") || !HasCapability(merged, "export-provenance") {
		t.Errorf("unexpected merged capabilities: %v", merged)
	}

	if got := MergeCapabilities(nil, extra); len(got) != 2 {
		t.Errorf("MergeCapabilities(nil, extra) length = %d, want 2", len(got))
	}

	if got := MergeCapabilities(role, nil); len(got) != 1 {
		t.Errorf("MergeCapabilities(role, nil) length = %d, want 1", len(got))
	}
}
