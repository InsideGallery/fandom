package account

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/InsideGallery/fandom/pkg/storage/models"
	"golang.org/x/crypto/bcrypt"
)

type fakeAccountRepository struct {
	accounts map[string]*Account
}

func newFakeAccountRepository() *fakeAccountRepository {
	return &fakeAccountRepository{
		accounts: make(map[string]*Account),
	}
}

func (r *fakeAccountRepository) CreateAccount(_ context.Context, account *Account) error {
	for _, existing := range r.accounts {
		if existing.Email == account.Email {
			return ErrAccountAlreadyExists
		}
	}

	r.accounts[account.ID] = account

	return nil
}

func (r *fakeAccountRepository) GetByEmail(_ context.Context, email string) (*Account, error) {
	for _, account := range r.accounts {
		if account.Email == email {
			return account, nil
		}
	}

	return nil, ErrAccountNotFound
}

func (r *fakeAccountRepository) GetByID(_ context.Context, id string) (*Account, error) {
	account, ok := r.accounts[id]
	if !ok {
		return nil, ErrAccountNotFound
	}

	return account, nil
}

func (r *fakeAccountRepository) ListAccounts(_ context.Context, offset, limit int64, role string) ([]*Account, error) {
	accounts := make([]*Account, 0, len(r.accounts))
	for _, account := range r.accounts {
		if role == "" || account.RoleID == role {
			accounts = append(accounts, account)
		}
	}

	sort.Slice(accounts, func(i, j int) bool {
		return accounts[i].ID < accounts[j].ID
	})

	if offset >= int64(len(accounts)) {
		return []*Account{}, nil
	}

	end := offset + limit
	if end > int64(len(accounts)) {
		end = int64(len(accounts))
	}

	return accounts[offset:end], nil
}

func (r *fakeAccountRepository) CountAccounts(_ context.Context, role string) (int64, error) {
	if role == "" {
		return int64(len(r.accounts)), nil
	}

	count := int64(0)
	for _, acc := range r.accounts {
		if acc.RoleID == role {
			count++
		}
	}

	return count, nil
}

func (r *fakeAccountRepository) UpdateRole(_ context.Context, id, roleID string) error {
	account, ok := r.accounts[id]
	if !ok {
		return ErrAccountNotFound
	}

	account.RoleID = roleID

	return nil
}

func (r *fakeAccountRepository) SetExtraScopes(_ context.Context, id string, scopes []string) error {
	account, ok := r.accounts[id]
	if !ok {
		return ErrAccountNotFound
	}

	account.ExtraScopes = scopes

	return nil
}

func (r *fakeAccountRepository) UpdatePassword(_ context.Context, id, passwordHash string) error {
	account, ok := r.accounts[id]
	if !ok {
		return ErrAccountNotFound
	}

	account.Password = passwordHash

	return nil
}

func (r *fakeAccountRepository) SetEmailConfirmation(_ context.Context, id, tokenHash string, expiresAt time.Time) error {
	account, ok := r.accounts[id]
	if !ok {
		return ErrAccountNotFound
	}

	account.EmailConfirmationTokenHash = tokenHash
	account.EmailConfirmationExpiresAt = &expiresAt

	return nil
}

func (r *fakeAccountRepository) GetByEmailConfirmationTokenHash(_ context.Context, tokenHash string) (*Account, error) {
	for _, account := range r.accounts {
		if account.EmailConfirmationTokenHash == tokenHash {
			return account, nil
		}
	}

	return nil, ErrAccountNotFound
}

func (r *fakeAccountRepository) ConfirmEmail(_ context.Context, id string, confirmedAt time.Time) error {
	account, ok := r.accounts[id]
	if !ok {
		return ErrAccountNotFound
	}

	account.EmailConfirmedAt = &confirmedAt
	account.EmailConfirmationTokenHash = ""
	account.EmailConfirmationExpiresAt = nil

	return nil
}

func (r *fakeAccountRepository) NamesByIDs(_ context.Context, ids []string) (map[string]AuthorRef, error) {
	result := make(map[string]AuthorRef, len(ids))
	for _, id := range ids {
		if acc, ok := r.accounts[id]; ok {
			result[id] = AuthorRef{ID: acc.ID, Name: acc.Email, Email: acc.Email}
		}
	}
	return result, nil
}

type fakeRoleRepository struct {
	roles map[string]*models.Role
}

func newFakeRoleRepository() *fakeRoleRepository {
	return &fakeRoleRepository{
		roles: make(map[string]*models.Role),
	}
}

func (r *fakeRoleRepository) GetByID(_ context.Context, id string) (*models.Role, error) {
	role, ok := r.roles[id]
	if !ok {
		return nil, ErrRoleNotFound
	}

	return role, nil
}

func TestCreateAccountHashesPasswordAndNormalizesEmail(t *testing.T) {
	t.Parallel()

	repo := newFakeAccountRepository()
	service := NewAccountService(repo, WithPasswordHashCost(bcrypt.MinCost))

	account, err := service.CreateAccount(context.Background(), CreateAccountInput{
		Email:       " User@Example.COM ",
		Password:    "correct horse",
		RoleID:      "contributor",
		ExtraScopes: []string{" write:own:/api/v1/wiki/proposals "},
	})
	if err != nil {
		t.Fatalf("CreateAccount() error = %v", err)
	}

	if account.ID == "" {
		t.Fatal("expected generated account id")
	}

	if account.Email != "user@example.com" {
		t.Fatalf("Email = %q, want normalized email", account.Email)
	}

	if account.Password == "correct horse" {
		t.Fatal("expected password hash, got plaintext password")
	}

	if err = bcrypt.CompareHashAndPassword([]byte(account.Password), []byte("correct horse")); err != nil {
		t.Fatalf("stored password hash does not match plaintext: %v", err)
	}

	cost, err := bcrypt.Cost([]byte(account.Password))
	if err != nil {
		t.Fatalf("bcrypt cost: %v", err)
	}

	if cost != bcrypt.MinCost {
		t.Fatalf("bcrypt cost = %d, want %d", cost, bcrypt.MinCost)
	}

	if account.ExtraScopes[0] != "write:own:/api/v1/wiki/proposals" {
		t.Fatalf("ExtraScopes[0] = %q, want trimmed scope", account.ExtraScopes[0])
	}

	if account.CreatedAt.IsZero() || account.UpdatedAt.IsZero() {
		t.Fatal("expected timestamps to be set")
	}
}

func TestAuthenticateNormalizesEmailAndVerifiesPassword(t *testing.T) {
	t.Parallel()

	repo := newFakeAccountRepository()
	service := NewAccountService(repo, WithPasswordHashCost(bcrypt.MinCost))

	created, err := service.CreateAccount(context.Background(), CreateAccountInput{
		Email:    "User@Example.COM",
		Password: "correct horse",
		RoleID:   DefaultRegisteredRoleID,
	})
	if err != nil {
		t.Fatalf("CreateAccount() error = %v", err)
	}

	authenticated, err := service.Authenticate(context.Background(), " user@example.com ", "correct horse")
	if err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}

	if authenticated.ID != created.ID {
		t.Fatalf("authenticated account ID = %q, want %q", authenticated.ID, created.ID)
	}

	_, err = service.Authenticate(context.Background(), "user@example.com", "wrong password")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Authenticate() error = %v, want %v", err, ErrInvalidCredentials)
	}
}

func TestResolveScopesMergesRoleAndAccountScopes(t *testing.T) {
	t.Parallel()

	repo := newFakeAccountRepository()
	roles := newFakeRoleRepository()
	roles.roles[DefaultRegisteredRoleID] = &models.Role{
		ID:           DefaultRegisteredRoleID,
		Name:         DefaultRegisteredRoleID,
		Scopes:       []string{"write:own:/api/v1/wiki/proposals"},
		Capabilities: []string{"wiki-propose"},
	}

	service := NewAccountService(
		repo,
		WithPasswordHashCost(bcrypt.MinCost),
		WithRoleRepository(roles),
	)

	acc, err := service.CreateAccount(context.Background(), CreateAccountInput{
		Email:       "user@example.com",
		Password:    "correct horse",
		RoleID:      DefaultRegisteredRoleID,
		ExtraScopes: []string{"write:own:/api/v1/wiki/proposals/drafts"},
	})
	if err != nil {
		t.Fatalf("CreateAccount() error = %v", err)
	}

	scopes, capabilities, err := service.ResolveScopes(context.Background(), acc)
	if err != nil {
		t.Fatalf("ResolveScopes() error = %v", err)
	}

	if !containsString(scopes, "write:own:/api/v1/wiki/proposals") {
		t.Fatalf("resolved scopes = %v, missing contributor scope", scopes)
	}

	if !containsString(scopes, "write:own:/api/v1/wiki/proposals/drafts") {
		t.Fatalf("resolved scopes = %v, missing account extra scope", scopes)
	}

	if !containsString(capabilities, "wiki-propose") {
		t.Fatalf("resolved capabilities = %v, missing role capability", capabilities)
	}
}

func TestVerifyPassword(t *testing.T) {
	t.Parallel()

	service := NewAccountService(newFakeAccountRepository(), WithPasswordHashCost(bcrypt.MinCost))
	account, err := service.CreateAccount(context.Background(), CreateAccountInput{
		Email:    "user@example.com",
		Password: "correct horse",
		RoleID:   "contributor",
	})
	if err != nil {
		t.Fatalf("CreateAccount() error = %v", err)
	}

	if err = service.VerifyPassword(account, "correct horse"); err != nil {
		t.Fatalf("VerifyPassword() error = %v", err)
	}

	err = service.VerifyPassword(account, "wrong password")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("VerifyPassword() error = %v, want %v", err, ErrInvalidCredentials)
	}
}

func TestChangePasswordVerifiesCurrentPasswordAndHashesNewPassword(t *testing.T) {
	t.Parallel()

	repo := newFakeAccountRepository()
	service := NewAccountService(repo, WithPasswordHashCost(bcrypt.MinCost))

	account, err := service.CreateAccount(context.Background(), CreateAccountInput{
		Email:    "user@example.com",
		Password: "old secret",
		RoleID:   DefaultRegisteredRoleID,
	})
	if err != nil {
		t.Fatalf("CreateAccount() error = %v", err)
	}

	updated, err := service.ChangePassword(context.Background(), account.ID, "old secret", "new secret")
	if err != nil {
		t.Fatalf("ChangePassword() error = %v", err)
	}

	if updated.Password == "new secret" {
		t.Fatal("stored password must be a bcrypt hash, not plaintext")
	}

	if err = bcrypt.CompareHashAndPassword([]byte(updated.Password), []byte("new secret")); err != nil {
		t.Fatalf("stored hash does not match new password: %v", err)
	}

	if _, err = service.Authenticate(context.Background(), "user@example.com", "old secret"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Authenticate(old password) error = %v, want %v", err, ErrInvalidCredentials)
	}

	if _, err = service.Authenticate(context.Background(), "user@example.com", "new secret"); err != nil {
		t.Fatalf("Authenticate(new password) error = %v", err)
	}
}

func TestChangePasswordRejectsWrongCurrentPassword(t *testing.T) {
	t.Parallel()

	repo := newFakeAccountRepository()
	service := NewAccountService(repo, WithPasswordHashCost(bcrypt.MinCost))

	account, err := service.CreateAccount(context.Background(), CreateAccountInput{
		Email:    "user@example.com",
		Password: "old secret",
		RoleID:   DefaultRegisteredRoleID,
	})
	if err != nil {
		t.Fatalf("CreateAccount() error = %v", err)
	}

	_, err = service.ChangePassword(context.Background(), account.ID, "wrong secret", "new secret")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("ChangePassword() error = %v, want %v", err, ErrInvalidCredentials)
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}

	return false
}

func TestCreateAccountRejectsWeakPassword(t *testing.T) {
	t.Parallel()

	service := NewAccountService(newFakeAccountRepository(), WithPasswordHashCost(bcrypt.MinCost))

	_, err := service.CreateAccount(context.Background(), CreateAccountInput{
		Email:    "user@example.com",
		Password: "short",
		RoleID:   "contributor",
	})
	if !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("CreateAccount() error = %v, want %v", err, ErrWeakPassword)
	}
}

func TestCreateAccountReturnsDuplicateEmailError(t *testing.T) {
	t.Parallel()

	repo := newFakeAccountRepository()
	service := NewAccountService(repo, WithPasswordHashCost(bcrypt.MinCost))

	input := CreateAccountInput{
		Email:    "user@example.com",
		Password: "correct horse",
		RoleID:   "contributor",
	}

	if _, err := service.CreateAccount(context.Background(), input); err != nil {
		t.Fatalf("first CreateAccount() error = %v", err)
	}

	_, err := service.CreateAccount(context.Background(), input)
	if !errors.Is(err, ErrAccountAlreadyExists) {
		t.Fatalf("second CreateAccount() error = %v, want %v", err, ErrAccountAlreadyExists)
	}
}

func TestBootstrapSuperadminUpsertsSingleAccount(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		seed    func(t *testing.T, service *AccountService, repo *fakeAccountRepository) string
		email   string
		pass    string
		wantID  string
		wantLen int
	}{
		{
			name:    "creates missing account",
			email:   " Admin@Example.COM ",
			pass:    "correct horse",
			wantLen: 1,
		},
		{
			name: "updates existing account",
			seed: func(t *testing.T, service *AccountService, repo *fakeAccountRepository) string {
				t.Helper()

				hash, err := service.HashPassword("old secret")
				if err != nil {
					t.Fatalf("HashPassword() error = %v", err)
				}

				repo.accounts["existing"] = &Account{
					ID:       "existing",
					Email:    "admin@example.com",
					Password: hash,
					RoleID:   RoleIDContributor,
				}

				return "existing"
			},
			email:   "admin@example.com",
			pass:    "new secret",
			wantID:  "existing",
			wantLen: 1,
		},
	}

	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			repo := newFakeAccountRepository()
			service := NewAccountService(repo, WithPasswordHashCost(bcrypt.MinCost))

			if testCase.seed != nil {
				testCase.wantID = testCase.seed(t, service, repo)
			}

			created, err := service.BootstrapSuperadmin(context.Background(), BootstrapSuperadminInput{
				Email:    testCase.email,
				Password: testCase.pass,
			})
			if err != nil {
				t.Fatalf("BootstrapSuperadmin() error = %v", err)
			}

			again, err := service.BootstrapSuperadmin(context.Background(), BootstrapSuperadminInput{
				Email:    testCase.email,
				Password: testCase.pass,
			})
			if err != nil {
				t.Fatalf("second BootstrapSuperadmin() error = %v", err)
			}

			if created.ID != again.ID {
				t.Fatalf("second BootstrapSuperadmin() ID = %q, want %q", again.ID, created.ID)
			}

			if testCase.wantID != "" && created.ID != testCase.wantID {
				t.Fatalf("BootstrapSuperadmin() ID = %q, want %q", created.ID, testCase.wantID)
			}

			if len(repo.accounts) != testCase.wantLen {
				t.Fatalf("account count = %d, want %d", len(repo.accounts), testCase.wantLen)
			}

			if created.Email != "admin@example.com" {
				t.Fatalf("Email = %q, want normalized admin@example.com", created.Email)
			}

			if created.RoleID != RoleIDSuperadmin {
				t.Fatalf("RoleID = %q, want %q", created.RoleID, RoleIDSuperadmin)
			}

			if err = service.VerifyPassword(created, testCase.pass); err != nil {
				t.Fatalf("VerifyPassword() error = %v", err)
			}
		})
	}
}

func TestAccountPasswordIsOmittedFromJSON(t *testing.T) {
	t.Parallel()

	data, err := json.Marshal(Account{
		ID:       "account-1",
		Email:    "user@example.com",
		Password: "secret",
		RoleID:   "contributor",
	})
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	if string(data) != `{"_id":"account-1","email":"user@example.com","role_id":"contributor","created_at":"0001-01-01T00:00:00Z","updated_at":"0001-01-01T00:00:00Z"}` {
		t.Fatalf("Marshal() = %s, password should be omitted", data)
	}
}
