package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/InsideGallery/fandom/pkg/scope"
	"github.com/InsideGallery/fandom/pkg/validate"
	"golang.org/x/crypto/bcrypt"
)

type AccountService struct {
	repo                    AccountRepository
	roles                   RoleRepository
	passwordHashCost        int
	emailConfirmationTTLDur time.Duration
}

type AccountServiceOption func(*AccountService)

type CreateAccountInput struct {
	Email       string
	Password    string
	RoleID      string
	ExtraScopes []string
}

type BootstrapSuperadminInput struct {
	Email    string
	Password string
}

const (
	ListAccountsDefaultPage     = 1
	ListAccountsDefaultLimit    = 25
	ListAccountsMaxLimit        = 100
	DefaultEmailConfirmationTTL = 24 * time.Hour
)

type ListAccountsInput struct {
	Page  int
	Limit int
	Role  string
}

type ListAccountsResult struct {
	Accounts []*Account
	Page     int
	Limit    int
	Total    int64
}

func NewAccountService(repo AccountRepository, opts ...AccountServiceOption) *AccountService {
	service := &AccountService{
		repo:                    repo,
		passwordHashCost:        bcrypt.DefaultCost,
		emailConfirmationTTLDur: DefaultEmailConfirmationTTL,
	}

	for _, opt := range opts {
		if opt != nil {
			opt(service)
		}
	}

	return service
}

func WithEmailConfirmationTTL(ttl time.Duration) AccountServiceOption {
	return func(service *AccountService) {
		if ttl > 0 {
			service.emailConfirmationTTLDur = ttl
		}
	}
}

func WithPasswordHashCost(cost int) AccountServiceOption {
	return func(service *AccountService) {
		service.passwordHashCost = normalizeBcryptCost(cost, bcrypt.DefaultCost)
	}
}

func WithRoleRepository(roles RoleRepository) AccountServiceOption {
	return func(service *AccountService) {
		service.roles = roles
	}
}

func (s *AccountService) CreateAccount(ctx context.Context, input CreateAccountInput) (*Account, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("%w: repository is required", ErrInvalidInput)
	}

	email := NormalizeEmail(input.Email)
	if email == "" {
		return nil, ErrInvalidEmail
	}

	roleID := strings.TrimSpace(input.RoleID)
	if err := validate.MongoID(roleID); err != nil {
		return nil, fmt.Errorf("%w: role_id: %w", ErrInvalidInput, err)
	}

	extraScopes, err := normalizeScopes(input.ExtraScopes)
	if err != nil {
		return nil, err
	}

	passwordHash, err := s.HashPassword(input.Password)
	if err != nil {
		return nil, err
	}

	id, err := generateID()
	if err != nil {
		return nil, fmt.Errorf("generate account id: %w", err)
	}

	now := time.Now().UTC()
	account := &Account{
		ID:          id,
		Email:       email,
		Password:    passwordHash,
		RoleID:      roleID,
		ExtraScopes: extraScopes,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err = account.Validate(); err != nil {
		return nil, fmt.Errorf("%w: account: %w", ErrInvalidInput, err)
	}

	if err = s.repo.CreateAccount(ctx, account); err != nil {
		return nil, err
	}

	return account, nil
}

func (s *AccountService) BootstrapSuperadmin(
	ctx context.Context,
	input BootstrapSuperadminInput,
) (*Account, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("%w: repository is required", ErrInvalidInput)
	}

	email := NormalizeEmail(input.Email)
	if email == "" {
		return nil, ErrInvalidEmail
	}

	existing, err := s.repo.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrAccountNotFound) {
			return s.CreateAccount(ctx, CreateAccountInput{
				Email:    email,
				Password: input.Password,
				RoleID:   RoleIDSuperadmin,
			})
		}

		return nil, err
	}

	passwordMatches := s.VerifyPassword(existing, input.Password) == nil
	if existing.RoleID == RoleIDSuperadmin && passwordMatches {
		return existing, nil
	}

	if existing.RoleID != RoleIDSuperadmin {
		if err = s.repo.UpdateRole(ctx, existing.ID, RoleIDSuperadmin); err != nil {
			return nil, err
		}
	}

	if !passwordMatches {
		passwordHash, hashErr := s.HashPassword(input.Password)
		if hashErr != nil {
			return nil, hashErr
		}

		if err = s.repo.UpdatePassword(ctx, existing.ID, passwordHash); err != nil {
			return nil, err
		}
	}

	return s.repo.GetByID(ctx, existing.ID)
}

func (s *AccountService) Authenticate(ctx context.Context, email, password string) (*Account, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("%w: repository is required", ErrInvalidInput)
	}

	normalizedEmail := NormalizeEmail(email)
	if normalizedEmail == "" {
		return nil, ErrInvalidCredentials
	}

	account, err := s.repo.GetByEmail(ctx, normalizedEmail)
	if err != nil {
		if errors.Is(err, ErrAccountNotFound) {
			return nil, ErrInvalidCredentials
		}

		return nil, err
	}

	if err = s.VerifyPassword(account, password); err != nil {
		return nil, err
	}

	// Email confirmation is intentionally deferred for local testing.
	// When enabled, reject unconfirmed accounts here with ErrEmailNotConfirmed.

	return account, nil
}

func (s *AccountService) ResolveScopes(ctx context.Context, account *Account) ([]string, []string, error) {
	if s == nil || s.roles == nil {
		return nil, nil, fmt.Errorf("%w: roles repository is required", ErrInvalidInput)
	}

	if account == nil {
		return nil, nil, fmt.Errorf("%w: account is required", ErrInvalidInput)
	}

	roleID := strings.TrimSpace(account.RoleID)
	if err := validate.MongoID(roleID); err != nil {
		return nil, nil, fmt.Errorf("%w: role_id: %w", ErrInvalidInput, err)
	}

	role, err := s.roles.GetByID(ctx, roleID)
	if err != nil {
		if errors.Is(err, ErrRoleNotFound) {
			return nil, nil, err
		}

		return nil, nil, fmt.Errorf("%w: role_id %q: %w", ErrRoleNotFound, roleID, err)
	}

	if role == nil {
		return nil, nil, fmt.Errorf("%w: role_id %q", ErrRoleNotFound, roleID)
	}

	roleScopes, err := normalizeScopes(role.Scopes)
	if err != nil {
		return nil, nil, err
	}

	extraScopes, err := normalizeScopes(account.ExtraScopes)
	if err != nil {
		return nil, nil, err
	}

	resolvedScopes := scope.MergeScopes(roleScopes, extraScopes)

	return cloneStrings(resolvedScopes), cloneStrings(role.Capabilities), nil
}

func (s *AccountService) ListAccounts(ctx context.Context, input ListAccountsInput) (ListAccountsResult, error) {
	if s == nil || s.repo == nil {
		return ListAccountsResult{}, fmt.Errorf("%w: repository is required", ErrInvalidInput)
	}

	normalized, err := normalizeListAccountsInput(input)
	if err != nil {
		return ListAccountsResult{}, err
	}

	offset := int64((normalized.Page - 1) * normalized.Limit)
	limit := int64(normalized.Limit)

	accounts, err := s.repo.ListAccounts(ctx, offset, limit, normalized.Role)
	if err != nil {
		return ListAccountsResult{}, err
	}

	total, err := s.repo.CountAccounts(ctx, normalized.Role)
	if err != nil {
		return ListAccountsResult{}, err
	}

	return ListAccountsResult{
		Accounts: accounts,
		Page:     normalized.Page,
		Limit:    normalized.Limit,
		Total:    total,
	}, nil
}

// CountByRole returns a map of role ID → account count.
// Repositories that do not implement StatsAccountRepository return an empty map.
func (s *AccountService) CountByRole(ctx context.Context) (map[string]int64, error) {
	if s == nil || s.repo == nil {
		return map[string]int64{}, fmt.Errorf("%w: repository is required", ErrInvalidInput)
	}

	statsRepo, ok := s.repo.(StatsAccountRepository)
	if !ok {
		return map[string]int64{}, nil
	}

	return statsRepo.CountByRole(ctx)
}

func (s *AccountService) UpdateRole(ctx context.Context, id, roleID string) (*Account, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("%w: repository is required", ErrInvalidInput)
	}

	if s.roles == nil {
		return nil, fmt.Errorf("%w: roles repository is required", ErrInvalidInput)
	}

	accountID, err := normalizeAccountID(id)
	if err != nil {
		return nil, err
	}

	normalizedRoleID := strings.TrimSpace(roleID)
	if err = validate.MongoID(normalizedRoleID); err != nil {
		return nil, fmt.Errorf("%w: role_id: %w", ErrInvalidInput, err)
	}

	role, err := s.roles.GetByID(ctx, normalizedRoleID)
	if err != nil {
		if errors.Is(err, ErrRoleNotFound) {
			return nil, err
		}

		return nil, fmt.Errorf("%w: role_id %q: %w", ErrRoleNotFound, normalizedRoleID, err)
	}

	if role == nil {
		return nil, fmt.Errorf("%w: role_id %q", ErrRoleNotFound, normalizedRoleID)
	}

	if err = s.repo.UpdateRole(ctx, accountID, normalizedRoleID); err != nil {
		return nil, err
	}

	return s.repo.GetByID(ctx, accountID)
}

func (s *AccountService) SetExtraScopes(ctx context.Context, id string, scopes []string) (*Account, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("%w: repository is required", ErrInvalidInput)
	}

	accountID, err := normalizeAccountID(id)
	if err != nil {
		return nil, err
	}

	normalizedScopes, err := normalizeScopes(scopes)
	if err != nil {
		return nil, err
	}

	if normalizedScopes == nil {
		normalizedScopes = []string{}
	}

	if err = s.repo.SetExtraScopes(ctx, accountID, normalizedScopes); err != nil {
		return nil, err
	}

	return s.repo.GetByID(ctx, accountID)
}

func (s *AccountService) ChangePassword(ctx context.Context, id, currentPassword, newPassword string) (*Account, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("%w: repository is required", ErrInvalidInput)
	}

	accountID, err := normalizeAccountID(id)
	if err != nil {
		return nil, err
	}

	acc, err := s.repo.GetByID(ctx, accountID)
	if err != nil {
		return nil, err
	}

	if err = s.VerifyPassword(acc, currentPassword); err != nil {
		return nil, err
	}

	passwordHash, err := s.HashPassword(newPassword)
	if err != nil {
		return nil, err
	}

	if err = s.repo.UpdatePassword(ctx, accountID, passwordHash); err != nil {
		return nil, err
	}

	return s.repo.GetByID(ctx, accountID)
}

func (s *AccountService) StartEmailConfirmation(ctx context.Context, id string) (string, error) {
	if s == nil || s.repo == nil {
		return "", fmt.Errorf("%w: repository is required", ErrInvalidInput)
	}

	accountID, err := normalizeAccountID(id)
	if err != nil {
		return "", err
	}

	acc, err := s.repo.GetByID(ctx, accountID)
	if err != nil {
		return "", err
	}

	if acc.IsEmailConfirmed() {
		return "", nil
	}

	token, tokenHash, err := generateConfirmationToken()
	if err != nil {
		return "", err
	}

	expiresAt := time.Now().UTC().Add(s.emailConfirmationTTL())
	if err = s.repo.SetEmailConfirmation(ctx, accountID, tokenHash, expiresAt); err != nil {
		return "", err
	}

	return token, nil
}

func (s *AccountService) ConfirmEmail(ctx context.Context, token string) (*Account, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("%w: repository is required", ErrInvalidInput)
	}

	tokenHash, err := confirmationTokenHash(token)
	if err != nil {
		return nil, err
	}

	acc, err := s.repo.GetByEmailConfirmationTokenHash(ctx, tokenHash)
	if err != nil {
		return nil, err
	}

	if acc.IsEmailConfirmed() {
		return acc, nil
	}

	now := time.Now().UTC()
	if acc.EmailConfirmationExpiresAt == nil || now.After(acc.EmailConfirmationExpiresAt.UTC()) {
		return nil, ErrConfirmationExpired
	}

	if err = s.repo.ConfirmEmail(ctx, acc.ID, now); err != nil {
		return nil, err
	}

	return s.repo.GetByID(ctx, acc.ID)
}

// NamesByIDs resolves the given account IDs to AuthorRef values in a single batch lookup.
func (s *AccountService) NamesByIDs(ctx context.Context, ids []string) (map[string]AuthorRef, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("%w: repository is required", ErrInvalidInput)
	}

	return s.repo.NamesByIDs(ctx, ids)
}

func (s *AccountService) emailConfirmationTTL() time.Duration {
	if s == nil || s.emailConfirmationTTLDur <= 0 {
		return DefaultEmailConfirmationTTL
	}

	return s.emailConfirmationTTLDur
}

func (s *AccountService) HashPassword(password string) (string, error) {
	if err := ValidatePlainPassword(password); err != nil {
		return "", err
	}

	cost := bcrypt.DefaultCost
	if s != nil {
		cost = s.passwordHashCost
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}

	return string(hash), nil
}

func (*AccountService) VerifyPassword(account *Account, password string) error {
	if account == nil || account.Password == "" {
		return ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(account.Password), []byte(password)); err != nil {
		return ErrInvalidCredentials
	}

	return nil
}

func ValidatePlainPassword(password string) error {
	switch {
	case len(password) < PasswordMinLength:
		return ErrWeakPassword
	case len(password) > PasswordMaxLength:
		return ErrPasswordTooLong
	default:
		return nil
	}
}

func normalizeBcryptCost(cost, fallback int) int {
	if cost < bcrypt.MinCost || cost > bcrypt.MaxCost {
		return fallback
	}

	return cost
}

func normalizeListAccountsInput(input ListAccountsInput) (ListAccountsInput, error) {
	if input.Page == 0 {
		input.Page = ListAccountsDefaultPage
	}

	if input.Limit == 0 {
		input.Limit = ListAccountsDefaultLimit
	}

	if input.Page < 1 {
		return ListAccountsInput{}, fmt.Errorf("%w: page must be greater than zero", ErrInvalidInput)
	}

	if input.Limit < 1 {
		return ListAccountsInput{}, fmt.Errorf("%w: limit must be greater than zero", ErrInvalidInput)
	}

	if input.Limit > ListAccountsMaxLimit {
		return ListAccountsInput{}, fmt.Errorf("%w: limit must be at most %d", ErrInvalidInput, ListAccountsMaxLimit)
	}

	input.Role = strings.TrimSpace(input.Role)

	return input, nil
}

func normalizeAccountID(id string) (string, error) {
	accountID := strings.TrimSpace(id)
	if err := validate.MongoID(accountID); err != nil {
		return "", fmt.Errorf("%w: account id: %w", ErrInvalidInput, err)
	}

	return accountID, nil
}

func normalizeScopes(scopes []string) ([]string, error) {
	if len(scopes) == 0 {
		return nil, nil
	}

	normalized := make([]string, 0, len(scopes))

	for i, scope := range scopes {
		value := strings.TrimSpace(scope)
		if value == "" {
			return nil, fmt.Errorf("%w: extra_scopes[%d]: %w", ErrInvalidInput, i, validate.ErrEmptyID)
		}

		if err := validate.MongoStringValue(value, ScopeMaxLength); err != nil {
			return nil, fmt.Errorf("%w: extra_scopes[%d]: %w", ErrInvalidInput, i, err)
		}

		normalized = append(normalized, value)
	}

	return normalized, nil
}

func cloneStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}

	clone := make([]string, len(values))
	copy(clone, values)

	return clone
}

func generateID() (string, error) {
	data := make([]byte, 12)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}

	return hex.EncodeToString(data), nil
}

func generateConfirmationToken() (token string, tokenHash string, err error) {
	data := make([]byte, 32)
	if _, err = rand.Read(data); err != nil {
		return "", "", err
	}

	token = base64.RawURLEncoding.EncodeToString(data)

	tokenHash, err = confirmationTokenHash(token)
	if err != nil {
		return "", "", err
	}

	return token, tokenHash, nil
}

func confirmationTokenHash(token string) (string, error) {
	value := strings.TrimSpace(token)
	if value == "" {
		return "", fmt.Errorf("%w: confirmation token is required", ErrInvalidInput)
	}

	sum := sha256.Sum256([]byte(value))

	return hex.EncodeToString(sum[:]), nil
}
