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

func TestPagesTextIndexModelIndexesTitleSlugAndSearchText(t *testing.T) {
	t.Parallel()

	model := pagesTextIndexModel()

	if *model.Options.Name != indexPagesText {
		t.Fatalf("index name = %q, want %q", *model.Options.Name, indexPagesText)
	}

	keys, ok := model.Keys.(bson.D)
	if !ok {
		t.Fatalf("keys = %#v, want bson.D", model.Keys)
	}

	if len(keys) != 3 {
		t.Fatalf("keys length = %d, want 3 (title, slug, search_text)", len(keys))
	}

	wantKeys := []struct{ key, value string }{
		{"title", textIndexKeyType},
		{"slug", textIndexKeyType},
		{"search_text", textIndexKeyType},
	}
	for i, want := range wantKeys {
		if keys[i].Key != want.key || keys[i].Value != want.value {
			t.Fatalf("key[%d] = %#v, want {%s %s}", i, keys[i], want.key, want.value)
		}
	}

	// title must have the highest weight to keep title matches ranking first.
	weights, ok := model.Options.Weights.(bson.D)
	if !ok || len(weights) < 1 {
		t.Fatalf("weights = %#v, want at least title weight defined", model.Options.Weights)
	}

	var titleWeight, slugWeight interface{}
	for _, w := range weights {
		switch w.Key {
		case "title":
			titleWeight = w.Value
		case "slug":
			slugWeight = w.Value
		}
	}

	tw, twOK := titleWeight.(int)
	sw, swOK := slugWeight.(int)
	if !twOK || !swOK {
		t.Fatalf("weights not int: title=%v slug=%v", titleWeight, slugWeight)
	}

	if tw <= sw {
		t.Fatalf("title weight %d must be greater than slug weight %d", tw, sw)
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

func TestPageListQueryAppliesPrefixRegexFilter(t *testing.T) {
	t.Parallel()

	filter, findOptions, err := pageListQuery(domainpage.Cursor{
		Prefix: "А",
		Limit:  25,
	})
	if err != nil {
		t.Fatalf("pageListQuery() error = %v", err)
	}

	titleFilter, ok := filter["title"].(bson.M)
	if !ok {
		t.Fatalf("filter = %#v, want title bson.M", filter)
	}

	regex, hasRegex := titleFilter["$regex"].(string)
	if !hasRegex || regex == "" {
		t.Fatalf("title filter = %#v, want $regex set", titleFilter)
	}

	if titleFilter["$options"] != "i" {
		t.Fatalf("title filter = %#v, want $options=i for case-insensitive match", titleFilter)
	}

	if findOptions.Collation == nil || findOptions.Collation.Locale != russianLocale {
		t.Fatalf("collation = %#v, want Russian collation", findOptions.Collation)
	}
}

func TestPageListQueryWithoutPrefixHasNoTitleFilter(t *testing.T) {
	t.Parallel()

	filter, _, err := pageListQuery(domainpage.Cursor{Limit: 10})
	if err != nil {
		t.Fatalf("pageListQuery() error = %v", err)
	}

	if _, ok := filter["title"]; ok {
		t.Fatalf("filter = %#v, want no title filter when prefix is empty", filter)
	}
}

func TestPageRandomPipelineFiltersSamplesPublishedPages(t *testing.T) {
	t.Parallel()

	pipeline := pageRandomPipeline("ru", "")

	if len(pipeline) < 2 {
		t.Fatalf("pipeline stages = %d, want at least 2 (match + sample)", len(pipeline))
	}

	// First stage must match current_revision exists and not empty
	firstMatch, ok := pipeline[0][0].Value.(bson.D)
	if !ok || pipeline[0][0].Key != "$match" {
		t.Fatalf("stage 0 = %#v, want $match", pipeline[0])
	}

	var hasCurrentRevision bool
	for _, kv := range firstMatch {
		if kv.Key == "current_revision" {
			hasCurrentRevision = true
		}
	}

	if !hasCurrentRevision {
		t.Fatalf("first $match = %#v, want current_revision filter", firstMatch)
	}

	// Last stage must be $sample with size 1
	last := pipeline[len(pipeline)-1]
	if last[0].Key != "$sample" {
		t.Fatalf("last stage = %#v, want $sample", last)
	}

	sampleDoc, ok := last[0].Value.(bson.D)
	if !ok || len(sampleDoc) == 0 || sampleDoc[0].Key != "size" || sampleDoc[0].Value != 1 {
		t.Fatalf("$sample = %#v, want {size: 1}", last[0].Value)
	}
}

func TestPageRandomPipelineWithLangAndCategoryAddsMatchStages(t *testing.T) {
	t.Parallel()

	pipeline := pageRandomPipeline("ru", "Персонажи")

	// stages: published filter + lang match + category match + $sample = 4
	if len(pipeline) != 4 {
		t.Fatalf("pipeline stages = %d, want 4 (published + lang + category + sample)", len(pipeline))
	}

	langMatch, ok := pipeline[1][0].Value.(bson.D)
	if !ok || pipeline[1][0].Key != "$match" {
		t.Fatalf("stage 1 = %#v, want $match for lang", pipeline[1])
	}

	if len(langMatch) != 1 || langMatch[0].Key != "language" || langMatch[0].Value != "ru" {
		t.Fatalf("lang match = %#v, want language=ru", langMatch)
	}

	catMatch, ok := pipeline[2][0].Value.(bson.D)
	if !ok || pipeline[2][0].Key != "$match" {
		t.Fatalf("stage 2 = %#v, want $match for category", pipeline[2])
	}

	if len(catMatch) != 1 || catMatch[0].Key != "categories" || catMatch[0].Value != "Персонажи" {
		t.Fatalf("category match = %#v, want categories=Персонажи", catMatch)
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
