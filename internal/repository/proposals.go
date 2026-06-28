package repository

import (
	"context"
	"fmt"
	"strings"

	domainproposal "github.com/InsideGallery/fandom/internal/domain/proposal"
	"github.com/InsideGallery/fandom/pkg/validate"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/InsideGallery/core/db/mongodb"
)

const (
	collectionProposals    = "proposals"
	indexProposalsStatusID = "status_1__id_1"
	proposalPendingStatus  = string(domainproposal.StatusPending)
	proposalRejectedStatus = string(domainproposal.StatusRejected)
	proposalStatusField    = "status"
	proposalModeratorField = "moderator_id"
	proposalDecidedAtField = "decided_at"
	proposalUpdatedAtField = "updated_at"
)

type Proposals struct {
	db *mongodb.MongoClient
}

func NewProposals(db *mongodb.MongoClient) *Proposals {
	return &Proposals{db: db}
}

func (s *Proposals) EnsureIndexes(ctx context.Context) error {
	db, err := s.requireDB()
	if err != nil {
		return err
	}

	_, err = db.Collection(collectionProposals).Indexes().CreateMany(ctx, proposalIndexModels())

	return err
}

func (s *Proposals) Create(ctx context.Context, proposal *domainproposal.Proposal) error {
	if err := proposal.NormalizeForCreate(); err != nil {
		return err
	}

	db, err := s.requireDB()
	if err != nil {
		return err
	}

	err = db.InsertOne(ctx, collectionProposals, proposal)
	if mongo.IsDuplicateKeyError(err) {
		return domainproposal.ErrProposalAlreadyExists
	}

	if err != nil {
		return fmt.Errorf("create proposal: %w", err)
	}

	return nil
}

func (s *Proposals) ListPending(ctx context.Context, cursor domainproposal.Cursor) ([]*domainproposal.Proposal, error) {
	filter, findOptions, err := proposalListPendingQuery(cursor)
	if err != nil {
		return nil, err
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	results, err := db.Find(ctx, collectionProposals, new(domainproposal.Proposal), filter, findOptions)
	if err != nil {
		return nil, fmt.Errorf("list pending proposals: %w", err)
	}

	return decodeProposals(results), nil
}

func (s *Proposals) GetByID(ctx context.Context, id string) (*domainproposal.Proposal, error) {
	proposalID, err := validateProposalID(id)
	if err != nil {
		return nil, err
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	proposal := new(domainproposal.Proposal)

	err = db.FindOne(ctx, collectionProposals, proposal, bson.D{{Key: "_id", Value: proposalID}})
	if err == mongo.ErrNoDocuments {
		return nil, domainproposal.ErrProposalNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get proposal by id: %w", err)
	}

	return proposal, nil
}

func (s *Proposals) Decide(
	ctx context.Context,
	id string,
	decision domainproposal.Decision,
) (*domainproposal.Proposal, error) {
	proposalID, err := validateProposalID(id)
	if err != nil {
		return nil, err
	}

	if err = decision.Normalize(); err != nil {
		return nil, err
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	updatedProposal := new(domainproposal.Proposal)
	updateOptions := options.FindOneAndUpdate().SetReturnDocument(options.After)

	err = db.Collection(collectionProposals).FindOneAndUpdate(
		ctx,
		proposalDecisionFilter(proposalID),
		proposalDecisionUpdate(decision),
		updateOptions,
	).Decode(updatedProposal)
	if err == nil {
		return updatedProposal, nil
	}

	if err != mongo.ErrNoDocuments {
		return nil, fmt.Errorf("decide proposal: %w", err)
	}

	count, countErr := db.CountDocuments(ctx, collectionProposals, bson.D{{Key: "_id", Value: proposalID}})
	if countErr != nil {
		return nil, fmt.Errorf("check proposal existence after decision conflict: %w", countErr)
	}

	if count == 0 {
		return nil, domainproposal.ErrProposalNotFound
	}

	return nil, domainproposal.ErrProposalDecisionConflict
}

func proposalIndexModels() []mongo.IndexModel {
	return []mongo.IndexModel{
		proposalsStatusIDIndexModel(),
	}
}

func proposalsStatusIDIndexModel() mongo.IndexModel {
	return mongo.IndexModel{
		Keys: bson.D{
			{Key: proposalStatusField, Value: 1},
			{Key: "_id", Value: 1},
		},
		Options: options.Index().SetName(indexProposalsStatusID),
	}
}

func proposalListPendingQuery(cursor domainproposal.Cursor) (bson.M, *options.FindOptions, error) {
	normalizedCursor, err := normalizeProposalRepositoryCursor(cursor)
	if err != nil {
		return nil, nil, err
	}

	filter := bson.M{proposalStatusField: proposalPendingStatus}
	if normalizedCursor.LastID != "" {
		filter["_id"] = bson.M{"$gt": normalizedCursor.LastID}
	}

	if normalizedCursor.Language != "" {
		filter["language"] = normalizedCursor.Language
	}

	return filter, proposalFindOptions(normalizedCursor), nil
}

func proposalFindOptions(cursor domainproposal.Cursor) *options.FindOptions {
	return options.Find().
		SetLimit(int64(cursor.Limit)).
		SetSort(bson.D{{Key: "_id", Value: 1}})
}

func proposalDecisionFilter(id string) bson.D {
	return bson.D{
		{Key: "_id", Value: id},
		{Key: proposalStatusField, Value: proposalPendingStatus},
	}
}

func proposalDecisionUpdate(decision domainproposal.Decision) bson.D {
	return bson.D{{Key: "$set", Value: bson.D{
		{Key: proposalStatusField, Value: string(decision.Status)},
		{Key: proposalModeratorField, Value: decision.ModeratorID},
		{Key: proposalDecidedAtField, Value: decision.DecidedAt},
		{Key: proposalUpdatedAtField, Value: decision.DecidedAt},
	}}}
}

func decodeProposals(results []interface{}) []*domainproposal.Proposal {
	proposals := make([]*domainproposal.Proposal, 0, len(results))
	for _, item := range results {
		proposal, ok := item.(domainproposal.Proposal)
		if !ok {
			continue
		}

		proposalCopy := proposal
		proposals = append(proposals, &proposalCopy)
	}

	return proposals
}

func (s *Proposals) requireDB() (*mongodb.MongoClient, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("%w: mongodb client is required", domainproposal.ErrInvalidInput)
	}

	return s.db, nil
}

func validateProposalID(id string) (string, error) {
	proposalID := strings.TrimSpace(id)
	if err := validate.MongoID(proposalID); err != nil {
		return "", fmt.Errorf("%w: proposal id: %w", domainproposal.ErrInvalidInput, err)
	}

	return proposalID, nil
}

func normalizeProposalRepositoryCursor(cursor domainproposal.Cursor) (domainproposal.Cursor, error) {
	limit := cursor.Limit
	if limit <= 0 {
		return domainproposal.Cursor{}, fmt.Errorf("%w: limit must be greater than zero", domainproposal.ErrInvalidInput)
	}

	if limit > domainproposal.MaxListLimit {
		limit = domainproposal.MaxListLimit
	}

	lastID := strings.TrimSpace(cursor.LastID)
	if lastID != "" {
		if err := validate.MongoID(lastID); err != nil {
			return domainproposal.Cursor{}, fmt.Errorf("%w: last_id: %w", domainproposal.ErrInvalidInput, err)
		}
	}

	return domainproposal.Cursor{
		LastID:   lastID,
		Limit:    limit,
		Language: strings.TrimSpace(cursor.Language),
	}, nil
}
