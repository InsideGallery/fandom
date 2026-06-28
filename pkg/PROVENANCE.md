# Package Provenance

Source repository: `git@github.com:InsideGallery/backend-ig.git`

Source commit: `6303efdc0c3d72f64e0351c4391b74a5cd81d6e4`

Copied packages:

- `pkg/scope`
- `pkg/middlewares`
- `pkg/validate`
- `pkg/objectstore`
- `pkg/mongomigrate`
- `pkg/storage/models/role.go`
- `pkg/storage/models/role_test.go`

Only local import paths were rewritten from `github.com/InsideGallery/inside.gallery` to `github.com/InsideGallery/fandom`.

Post-copy trims (ACK-054):
- `pkg/middlewares/scope_auth.go`: removed `allowLegacySellerOnboarding` and related legacy role constants (gallery/NFC/art-seller code unreachable in a wiki).
- `pkg/middlewares/rate_limit.go`: removed `ScanIPMax`, `ScanIPWindow`, `ChallengePollingMax`, `ChallengePollingWindow` (NFC/challenge endpoints absent in the wiki).
- `pkg/middlewares/claims.go`: removed `NFCTokenDuration`, `ArtTokenDuration` (NFC/art token lifetimes unused in the wiki).
- `pkg/storage/models/role.go`: removed `owner`, `artist`, `gallery`, `art-expert` roles and their `PredefinedRoles()` entries (gallery platform roles; wiki uses its own role set in `internal/domain/account/roles.go`).
- `pkg/storage/models/role.go`, `pkg/storage/models/role_test.go`, `pkg/middlewares/scope_auth_test.go` (ACK-151): removed remaining `PredefinedRoles()` func and `RoleIDPassportManager`/`RoleIDArtModerator`/`RoleIDPlatformAdmin` consts — dead gallery authz surface never referenced outside tests.
