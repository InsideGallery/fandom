package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/InsideGallery/fandom/internal/domain/account"
	"github.com/InsideGallery/fandom/pkg/storage/models"
	"github.com/InsideGallery/fandom/pkg/validate"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/InsideGallery/core/db/mongodb"
)

const (
	collectionRoles = "roles"
	indexRolesName  = "name_1"
)

type Roles struct {
	db *mongodb.MongoClient
}

func NewRoles(db *mongodb.MongoClient) *Roles {
	return &Roles{db: db}
}

func (s *Roles) EnsureIndexes(ctx context.Context) error {
	db, err := s.requireDB()
	if err != nil {
		return err
	}

	_, err = db.Collection(collectionRoles).Indexes().CreateOne(ctx, rolesNameIndexModel())

	return err
}

func (s *Roles) GetByID(ctx context.Context, id string) (*models.Role, error) {
	roleID := strings.TrimSpace(id)
	if err := validate.MongoID(roleID); err != nil {
		return nil, fmt.Errorf("%w: role id: %w", account.ErrInvalidInput, err)
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	role := new(models.Role)

	err = db.FindOne(ctx, collectionRoles, role, bson.D{{Key: "_id", Value: roleID}})
	if err == mongo.ErrNoDocuments {
		return nil, account.ErrRoleNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get role by id: %w", err)
	}

	return role, nil
}

func (s *Roles) GetByName(ctx context.Context, name string) (*models.Role, error) {
	roleName := strings.TrimSpace(name)
	if err := validate.MongoID(roleName); err != nil {
		return nil, fmt.Errorf("%w: role name: %w", account.ErrInvalidInput, err)
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	role := new(models.Role)

	err = db.FindOne(ctx, collectionRoles, role, bson.D{{Key: "name", Value: roleName}})
	if err == mongo.ErrNoDocuments {
		return nil, account.ErrRoleNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get role by name: %w", err)
	}

	return role, nil
}

func rolesNameIndexModel() mongo.IndexModel {
	return mongo.IndexModel{
		Keys: bson.D{{Key: "name", Value: 1}},
		Options: options.Index().
			SetName(indexRolesName).
			SetUnique(true),
	}
}

func (s *Roles) requireDB() (*mongodb.MongoClient, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("%w: mongodb client is required", account.ErrInvalidInput)
	}

	return s.db, nil
}
