package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/InsideGallery/fandom/pkg/validate"
	"go.mongodb.org/mongo-driver/bson"
)

func TestPagesLangSlugIndexModelIsCompoundUnique(t *testing.T) {
	t.Parallel()

	model := pagesLangSlugIndexModel()

	if *model.Options.Name != indexPagesLangSlug {
		t.Fatalf("index name = %q, want %q", *model.Options.Name, indexPagesLangSlug)
	}

	if model.Options.Unique == nil || !*model.Options.Unique {
		t.Fatal("expected unique compound language+slug index")
	}

	keys, ok := model.Keys.(bson.D)
	if !ok || len(keys) != 2 {
		t.Fatalf("keys = %#v, want 2-field bson.D", model.Keys)
	}

	if keys[0].Key != "language" || keys[1].Key != "slug" {
		t.Fatalf("keys = %#v, want [{language 1} {slug 1}]", keys)
	}
}

func TestPagesTextIndexModelIndexesTitleAndSlug(t *testing.T) {
	t.Parallel()

	model := pagesTextIndexModel()

	if *model.Options.Name != indexPagesText {
		t.Fatalf("index name = %q, want %q", *model.Options.Name, indexPagesText)
	}

	keys, ok := model.Keys.(bson.D)
	if !ok {
		t.Fatalf("keys = %#v, want bson.D", model.Keys)
	}

	if len(keys) != 2 {
		t.Fatalf("keys length = %d, want 2", len(keys))
	}

	if keys[0].Key != "title" || keys[0].Value != textIndexKeyType {
		t.Fatalf("first key = %#v, want title text", keys[0])
	}

	if keys[1].Key != "slug" || keys[1].Value != textIndexKeyType {
		t.Fatalf("second key = %#v, want slug text", keys[1])
	}
}

func TestPagesValidationRejectsInvalidInputsBeforeDB(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewPages(nil)

	tests := []struct {
		name string
		run  func() error
	}{
		{
			name: "nil create",
			run: func() error {
				return store.Create(ctx, nil)
			},
		},
		{
			name: "empty id lookup",
			run: func() error {
				_, err := store.GetByID(ctx, "")
				return err
			},
		},
		{
			name: "empty slug lookup",
			run: func() error {
				_, err := store.GetBySlug(ctx, "")
				return err
			},
		},
		{
			name: "zero list limit",
			run: func() error {
				_, err := store.List(ctx, domainpage.Cursor{Limit: 0})
				return err
			},
		},
		{
			name: "invalid list cursor",
			run: func() error {
				_, err := store.List(ctx, domainpage.Cursor{LastID: "\n", Limit: 10})
				return err
			},
		},
		{
			name: "empty search query",
			run: func() error {
				_, err := store.Search(ctx, "", domainpage.Cursor{Limit: 10})
				return err
			},
		},
		{
			name: "too long search query",
			run: func() error {
				_, err := store.Search(ctx, strings.Repeat("a", validate.MaxFilterStringLength), domainpage.Cursor{Limit: 10})
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.run()
			if !errors.Is(err, domainpage.ErrInvalidInput) {
				t.Fatalf("error = %v, want %v", err, domainpage.ErrInvalidInput)
			}
		})
	}
}

func TestPageListQueryUsesLastIDCursor(t *testing.T) {
	t.Parallel()

	filter, findOptions, err := pageListQuery(domainpage.Cursor{
		LastID: "page-1",
		Limit:  25,
	})
	if err != nil {
		t.Fatalf("pageListQuery() error = %v", err)
	}

	if filter["_id"].(bson.M)["$gt"] != "page-1" {
		t.Fatalf("filter = %#v, want _id > page-1", filter)
	}

	if findOptions.Limit == nil || *findOptions.Limit != 25 {
		t.Fatalf("limit = %v, want 25", findOptions.Limit)
	}

	if findOptions.Collation == nil || findOptions.Collation.Locale != russianLocale {
		t.Fatalf("collation = %#v, want Russian collation", findOptions.Collation)
	}
}

func TestPageSearchQueryUsesMongoTextSearch(t *testing.T) {
	t.Parallel()

	filter, _, err := pageSearchQuery("Акк.*", domainpage.Cursor{Limit: 10})
	if err != nil {
		t.Fatalf("pageSearchQuery() error = %v", err)
	}

	textFilter, ok := filter["$text"]
	if !ok {
		t.Fatalf("filter = %#v, missing $text", filter)
	}

	search, ok := textFilter.(bson.M)["$search"]
	if !ok {
		t.Fatalf("$text = %#v, missing $search", textFilter)
	}

	if search != "Акк.*" {
		t.Fatalf("$search = %q, want raw text query", search)
	}
}

func TestPagesCategoriesIndexModelIsMultikey(t *testing.T) {
	t.Parallel()

	model := pagesCategoriesIndexModel()

	if *model.Options.Name != indexPagesCategories {
		t.Fatalf("index name = %q, want %q", *model.Options.Name, indexPagesCategories)
	}

	keys, ok := model.Keys.(bson.D)
	if !ok {
		t.Fatalf("keys = %#v, want bson.D", model.Keys)
	}

	if len(keys) != 1 || keys[0].Key != "categories" || keys[0].Value != 1 {
		t.Fatalf("keys = %#v, want [{categories 1}]", keys)
	}
}

func TestPageCategoryQueryFiltersOnCategoryName(t *testing.T) {
	t.Parallel()

	filter, findOptions, err := pageCategoryQuery("Война", domainpage.Cursor{Limit: 10})
	if err != nil {
		t.Fatalf("pageCategoryQuery() error = %v", err)
	}

	if filter["categories"] != "Война" {
		t.Fatalf("filter = %#v, want categories=Война", filter)
	}

	if findOptions.Limit == nil || *findOptions.Limit != 10 {
		t.Fatalf("limit = %v, want 10", findOptions.Limit)
	}

	if findOptions.Collation == nil || findOptions.Collation.Locale != russianLocale {
		t.Fatalf("collation = %#v, want Russian collation", findOptions.Collation)
	}
}

func TestPageCategoryQueryWithCursorAddsIDFilter(t *testing.T) {
	t.Parallel()

	filter, _, err := pageCategoryQuery("Лор", domainpage.Cursor{LastID: "page-5", Limit: 10})
	if err != nil {
		t.Fatalf("pageCategoryQuery() error = %v", err)
	}

	if filter["categories"] != "Лор" {
		t.Fatalf("filter = %#v, want categories=Лор", filter)
	}

	idFilter, ok := filter["_id"].(bson.M)
	if !ok || idFilter["$gt"] != "page-5" {
		t.Fatalf("_id filter = %#v, want {$gt: page-5}", filter["_id"])
	}
}

func TestPageCategoryQueryRejectsEmptyName(t *testing.T) {
	t.Parallel()

	_, _, err := pageCategoryQuery("", domainpage.Cursor{Limit: 10})
	if !errors.Is(err, domainpage.ErrInvalidInput) {
		t.Fatalf("error = %v, want ErrInvalidInput", err)
	}
}

func TestPageOutboundLinksPipelineIncludesCategories(t *testing.T) {
	t.Parallel()

	pipeline := pageOutboundLinksPipeline("")

	var projectStage bson.D
	for _, stage := range pipeline {
		if stage[0].Key == "$project" {
			projectStage, _ = stage[0].Value.(bson.D)
			break
		}
	}

	if projectStage == nil {
		t.Fatal("$project stage not found in pipeline")
	}

	var hasCategories bool
	for _, field := range projectStage {
		if field.Key == "categories" {
			hasCategories = true
			break
		}
	}

	if !hasCategories {
		t.Fatalf("$project stage = %#v, missing categories field", projectStage)
	}
}

func TestDecodePageLinksRoundTripsCategories(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		projection pageLinksProjection
		wantCats   []string
	}{
		{
			name: "two categories",
			projection: pageLinksProjection{
				ID:              "page-1",
				Slug:            "page-one",
				Title:           "Page One",
				CurrentRevision: "rev-1",
				Categories:      []string{"Персонажи", "Герои"},
			},
			wantCats: []string{"Персонажи", "Герои"},
		},
		{
			name: "no categories",
			projection: pageLinksProjection{
				ID:    "page-2",
				Slug:  "page-two",
				Title: "Page Two",
			},
			wantCats: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := decodePageLinks([]interface{}{tc.projection})
			if len(got) != 1 {
				t.Fatalf("len = %d, want 1", len(got))
			}

			if len(got[0].Categories) != len(tc.wantCats) {
				t.Fatalf("Categories = %v, want %v", got[0].Categories, tc.wantCats)
			}

			for i, cat := range tc.wantCats {
				if got[0].Categories[i] != cat {
					t.Fatalf("Categories[%d] = %q, want %q", i, got[0].Categories[i], cat)
				}
			}
		})
	}
}

func TestPagesCategoriesAggregationPipelineUnwindsAndGroups(t *testing.T) {
	t.Parallel()

	pipeline := pagesCategoriesAggregationPipeline("")
	if len(pipeline) != 3 {
		t.Fatalf("pipeline stage count = %d, want 3 (no lang filter)", len(pipeline))
	}

	if _, ok := pipeline[0][0].Value.(string); pipeline[0][0].Key != "$unwind" || !ok {
		t.Fatalf("stage 0 = %#v, want $unwind", pipeline[0])
	}

	if pipeline[1][0].Key != "$group" {
		t.Fatalf("stage 1 = %#v, want $group", pipeline[1])
	}

	if pipeline[2][0].Key != "$sort" {
		t.Fatalf("stage 2 = %#v, want $sort", pipeline[2])
	}

	pipelineWithLang := pagesCategoriesAggregationPipeline("ru")
	if len(pipelineWithLang) != 4 {
		t.Fatalf("pipeline stage count = %d, want 4 (with lang filter)", len(pipelineWithLang))
	}

	if pipelineWithLang[0][0].Key != "$match" {
		t.Fatalf("stage 0 = %#v, want $match for lang filter", pipelineWithLang[0])
	}
}
