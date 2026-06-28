package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/InsideGallery/fandom/internal/domain/account"
	"github.com/InsideGallery/fandom/pkg/validate"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/InsideGallery/core/db/mongodb"
)

const (
	collectionAccounts             = "accounts"
	indexAccountsEmail             = "email_1"
	indexAccountsEmailConfirmation = "email_confirmation_token_hash_1"
)

type Accounts struct {
	db *mongodb.MongoClient
}

func NewAccounts(db *mongodb.MongoClient) *Accounts {
	return &Accounts{db: db}
}

func (s *Accounts) EnsureIndexes(ctx context.Context) error {
	db, err := s.requireDB()
	if err != nil {
		return err
	}

	_, err = db.Collection(collectionAccounts).Indexes().CreateMany(ctx, []mongo.IndexModel{
		accountsEmailIndexModel(),
		accountsEmailConfirmationIndexModel(),
	})

	return err
}

func (s *Accounts) CreateAccount(ctx context.Context, acc *account.Account) error {
	if acc == nil {
		return fmt.Errorf("%w: account is required", account.ErrInvalidInput)
	}

	acc.Email = account.NormalizeEmail(acc.Email)
	acc.RoleID = strings.TrimSpace(acc.RoleID)

	if err := acc.Validate(); err != nil {
		return fmt.Errorf("%w: account: %w", account.ErrInvalidInput, err)
	}

	db, err := s.requireDB()
	if err != nil {
		return err
	}

	err = db.InsertOne(ctx, collectionAccounts, acc)
	if mongo.IsDuplicateKeyError(err) {
		return account.ErrAccountAlreadyExists
	}

	if err != nil {
		return fmt.Errorf("create account: %w", err)
	}

	return nil
}

func (s *Accounts) GetByEmail(ctx context.Context, email string) (*account.Account, error) {
	normalizedEmail := account.NormalizeEmail(email)
	if err := validate.Instance().Var(normalizedEmail, "required,email,max=254"); err != nil {
		return nil, fmt.Errorf("%w: email: %w", account.ErrInvalidInput, err)
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	acc := new(account.Account)

	err = db.FindOne(ctx, collectionAccounts, acc, bson.D{{Key: "email", Value: normalizedEmail}})
	if err == mongo.ErrNoDocuments {
		return nil, account.ErrAccountNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get account by email: %w", err)
	}

	return acc, nil
}

func (s *Accounts) GetByID(ctx context.Context, id string) (*account.Account, error) {
	accountID, err := validateAccountID(id)
	if err != nil {
		return nil, err
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	acc := new(account.Account)

	err = db.FindOne(ctx, collectionAccounts, acc, bson.D{{Key: "_id", Value: accountID}})
	if err == mongo.ErrNoDocuments {
		return nil, account.ErrAccountNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get account by id: %w", err)
	}

	return acc, nil
}

func (s *Accounts) ListAccounts(ctx context.Context, offset, limit int64, role string) ([]*account.Account, error) {
	if offset < 0 {
		return nil, fmt.Errorf("%w: offset must not be negative", account.ErrInvalidInput)
	}

	if limit <= 0 {
		return nil, fmt.Errorf("%w: limit must be greater than zero", account.ErrInvalidInput)
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	findOptions := options.Find().
		SetSkip(offset).
		SetLimit(limit).
		SetSort(bson.D{{Key: "_id", Value: 1}})

	filter := listAccountsFilter(role)

	results, err := db.Find(ctx, collectionAccounts, new(account.Account), filter, findOptions)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}

	accounts := make([]*account.Account, 0, len(results))
	for _, item := range results {
		acc, ok := item.(account.Account)
		if !ok {
			continue
		}

		accountCopy := acc
		accounts = append(accounts, &accountCopy)
	}

	return accounts, nil
}

func (s *Accounts) CountAccounts(ctx context.Context, role string) (int64, error) {
	db, err := s.requireDB()
	if err != nil {
		return 0, err
	}

	filter := listAccountsFilter(role)

	total, err := db.CountDocuments(ctx, collectionAccounts, filter)
	if err != nil {
		return 0, fmt.Errorf("count accounts: %w", err)
	}

	return total, nil
}

func listAccountsFilter(role string) bson.D {
	if role == "" {
		return bson.D{}
	}

	return bson.D{{Key: "role_id", Value: role}}
}

func (s *Accounts) UpdateRole(ctx context.Context, id, roleID string) error {
	accountID, err := validateAccountID(id)
	if err != nil {
		return err
	}

	normalizedRoleID := strings.TrimSpace(roleID)
	if err = validate.MongoID(normalizedRoleID); err != nil {
		return fmt.Errorf("%w: role_id: %w", account.ErrInvalidInput, err)
	}

	db, err := s.requireDB()
	if err != nil {
		return err
	}

	result, err := db.Collection(collectionAccounts).UpdateOne(
		ctx,
		bson.D{{Key: "_id", Value: accountID}},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "role_id", Value: normalizedRoleID},
			{Key: "updated_at", Value: time.Now().UTC()},
		}}},
	)
	if err != nil {
		return fmt.Errorf("update account role: %w", err)
	}

	if result.MatchedCount == 0 {
		return account.ErrAccountNotFound
	}

	return nil
}

func (s *Accounts) SetExtraScopes(ctx context.Context, id string, scopes []string) error {
	accountID, err := validateAccountID(id)
	if err != nil {
		return err
	}

	normalizedScopes, err := normalizeAccountScopes(scopes)
	if err != nil {
		return err
	}

	db, err := s.requireDB()
	if err != nil {
		return err
	}

	result, err := db.Collection(collectionAccounts).UpdateOne(
		ctx,
		bson.D{{Key: "_id", Value: accountID}},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "extra_scopes", Value: normalizedScopes},
			{Key: "updated_at", Value: time.Now().UTC()},
		}}},
	)
	if err != nil {
		return fmt.Errorf("set account extra scopes: %w", err)
	}

	if result.MatchedCount == 0 {
		return account.ErrAccountNotFound
	}

	return nil
}

func (s *Accounts) UpdatePassword(ctx context.Context, id, passwordHash string) error {
	accountID, err := validateAccountID(id)
	if err != nil {
		return err
	}

	normalizedPasswordHash := strings.TrimSpace(passwordHash)
	if err = validate.MongoStringValue(normalizedPasswordHash, account.PasswordMaxLength); err != nil {
		return fmt.Errorf("%w: password: %w", account.ErrInvalidInput, err)
	}

	if normalizedPasswordHash == "" {
		return fmt.Errorf("%w: password is required", account.ErrInvalidInput)
	}

	db, err := s.requireDB()
	if err != nil {
		return err
	}

	result, err := db.Collection(collectionAccounts).UpdateOne(
		ctx,
		bson.D{{Key: "_id", Value: accountID}},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "password", Value: normalizedPasswordHash},
			{Key: "updated_at", Value: time.Now().UTC()},
		}}},
	)
	if err != nil {
		return fmt.Errorf("update account password: %w", err)
	}

	if result.MatchedCount == 0 {
		return account.ErrAccountNotFound
	}

	return nil
}

func (s *Accounts) SetEmailConfirmation(ctx context.Context, id, tokenHash string, expiresAt time.Time) error {
	accountID, err := validateAccountID(id)
	if err != nil {
		return err
	}

	normalizedTokenHash := strings.TrimSpace(tokenHash)
	if err = validate.MongoStringValue(normalizedTokenHash, account.PasswordMaxLength); err != nil {
		return fmt.Errorf("%w: email confirmation token: %w", account.ErrInvalidInput, err)
	}

	if normalizedTokenHash == "" {
		return fmt.Errorf("%w: email confirmation token is required", account.ErrInvalidInput)
	}

	if expiresAt.IsZero() {
		return fmt.Errorf("%w: email confirmation expiry is required", account.ErrInvalidInput)
	}

	db, err := s.requireDB()
	if err != nil {
		return err
	}

	result, err := db.Collection(collectionAccounts).UpdateOne(
		ctx,
		bson.D{{Key: "_id", Value: accountID}},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "email_confirmation_token_hash", Value: normalizedTokenHash},
			{Key: "email_confirmation_expires_at", Value: expiresAt.UTC()},
			{Key: "updated_at", Value: time.Now().UTC()},
		}}},
	)
	if err != nil {
		return fmt.Errorf("set account email confirmation: %w", err)
	}

	if result.MatchedCount == 0 {
		return account.ErrAccountNotFound
	}

	return nil
}

func (s *Accounts) GetByEmailConfirmationTokenHash(ctx context.Context, tokenHash string) (*account.Account, error) {
	normalizedTokenHash := strings.TrimSpace(tokenHash)
	if err := validate.MongoStringValue(normalizedTokenHash, account.PasswordMaxLength); err != nil {
		return nil, fmt.Errorf("%w: email confirmation token: %w", account.ErrInvalidInput, err)
	}

	if normalizedTokenHash == "" {
		return nil, fmt.Errorf("%w: email confirmation token is required", account.ErrInvalidInput)
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	acc := new(account.Account)

	err = db.FindOne(ctx, collectionAccounts, acc, bson.D{{Key: "email_confirmation_token_hash", Value: normalizedTokenHash}})
	if err == mongo.ErrNoDocuments {
		return nil, account.ErrAccountNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get account by email confirmation token: %w", err)
	}

	return acc, nil
}

func (s *Accounts) ConfirmEmail(ctx context.Context, id string, confirmedAt time.Time) error {
	accountID, err := validateAccountID(id)
	if err != nil {
		return err
	}

	if confirmedAt.IsZero() {
		return fmt.Errorf("%w: confirmed_at is required", account.ErrInvalidInput)
	}

	now := time.Now().UTC()

	db, err := s.requireDB()
	if err != nil {
		return err
	}

	result, err := db.Collection(collectionAccounts).UpdateOne(
		ctx,
		bson.D{{Key: "_id", Value: accountID}},
		bson.D{
			{Key: "$set", Value: bson.D{
				{Key: "email_confirmed_at", Value: confirmedAt.UTC()},
				{Key: "updated_at", Value: now},
			}},
			{Key: "$unset", Value: bson.D{
				{Key: "email_confirmation_token_hash", Value: ""},
				{Key: "email_confirmation_expires_at", Value: ""},
			}},
		},
	)
	if err != nil {
		return fmt.Errorf("confirm account email: %w", err)
	}

	if result.MatchedCount == 0 {
		return account.ErrAccountNotFound
	}

	return nil
}

// roleCountProjection is used internally to decode the per-role count aggregation.
type roleCountProjection struct {
	RoleID string `bson:"_id"`
	Count  int64  `bson:"count"`
}

// CountByRole returns a map of role ID → account count for all roles with at least one account.
func (s *Accounts) CountByRole(ctx context.Context) (map[string]int64, error) {
	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	pipeline := bson.A{
		bson.D{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: "$role_id"},
			{Key: "count", Value: bson.D{{Key: "$sum", Value: 1}}},
		}}},
	}

	cursor, err := db.Collection(collectionAccounts).Aggregate(ctx, pipeline)
	if err != nil {
		return nil, fmt.Errorf("count accounts by role: %w", err)
	}
	defer cursor.Close(ctx)

	result := make(map[string]int64)

	for cursor.Next(ctx) {
		var proj roleCountProjection
		if decodeErr := cursor.Decode(&proj); decodeErr != nil {
			continue
		}

		result[proj.RoleID] = proj.Count
	}

	if err = cursor.Err(); err != nil {
		return nil, fmt.Errorf("count accounts by role cursor: %w", err)
	}

	return result, nil
}

func (s *Accounts) NamesByIDs(ctx context.Context, ids []string) (map[string]account.AuthorRef, error) {
	if len(ids) == 0 {
		return map[string]account.AuthorRef{}, nil
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	unique := deduplicateIDs(ids)

	cursor, err := db.Collection(collectionAccounts).Find(
		ctx,
		namesByIDsFilter(unique),
		options.Find().SetProjection(bson.D{
			{Key: "_id", Value: 1},
			{Key: "email", Value: 1},
			{Key: "name", Value: 1},
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("names by ids: %w", err)
	}
	defer cursor.Close(ctx)

	result := make(map[string]account.AuthorRef, len(unique))

	for cursor.Next(ctx) {
		var acc account.Account
		if err := cursor.Decode(&acc); err != nil {
			continue
		}

		displayName := acc.Email
		if acc.Name != "" {
			displayName = acc.Name
		}

		result[acc.ID] = account.AuthorRef{
			ID:    acc.ID,
			Name:  displayName,
			Email: acc.Email,
		}
	}

	if err := cursor.Err(); err != nil {
		return nil, fmt.Errorf("names by ids cursor: %w", err)
	}

	return result, nil
}

func namesByIDsFilter(ids []string) bson.D {
	return bson.D{{Key: "_id", Value: bson.D{{Key: "$in", Value: ids}}}}
}

func deduplicateIDs(ids []string) []string {
	seen := make(map[string]struct{}, len(ids))

	result := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			result = append(result, id)
		}
	}

	return result
}

func accountsEmailIndexModel() mongo.IndexModel {
	return mongo.IndexModel{
		Keys: bson.D{{Key: "email", Value: 1}},
		Options: options.Index().
			SetName(indexAccountsEmail).
			SetUnique(true),
	}
}

func accountsEmailConfirmationIndexModel() mongo.IndexModel {
	return mongo.IndexModel{
		Keys: bson.D{{Key: "email_confirmation_token_hash", Value: 1}},
		Options: options.Index().
			SetName(indexAccountsEmailConfirmation).
			SetUnique(true).
			SetSparse(true),
	}
}

func (s *Accounts) requireDB() (*mongodb.MongoClient, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("%w: mongodb client is required", account.ErrInvalidInput)
	}

	return s.db, nil
}

func validateAccountID(id string) (string, error) {
	accountID := strings.TrimSpace(id)
	if err := validate.MongoID(accountID); err != nil {
		return "", fmt.Errorf("%w: account id: %w", account.ErrInvalidInput, err)
	}

	return accountID, nil
}

func normalizeAccountScopes(scopes []string) ([]string, error) {
	if len(scopes) == 0 {
		return []string{}, nil
	}

	normalized := make([]string, 0, len(scopes))

	for i, scope := range scopes {
		value := strings.TrimSpace(scope)
		if value == "" {
			return nil, fmt.Errorf("%w: extra_scopes[%d]: %w", account.ErrInvalidInput, i, validate.ErrEmptyID)
		}

		if err := validate.MongoStringValue(value, account.ScopeMaxLength); err != nil {
			return nil, fmt.Errorf("%w: extra_scopes[%d]: %w", account.ErrInvalidInput, i, err)
		}

		normalized = append(normalized, value)
	}

	return normalized, nil
}
