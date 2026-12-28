package scraper

import (
	"context"
	"strings"
	"testing"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubTagFinder struct {
	tags []*models.Tag
}

func (s stubTagFinder) Find(_ context.Context, id int) (*models.Tag, error) {
	for _, t := range s.tags {
		if t.ID == id {
			return t, nil
		}
	}
	return nil, nil
}

func (s stubTagFinder) FindMany(_ context.Context, ids []int) ([]*models.Tag, error) {
	var ret []*models.Tag
	for _, id := range ids {
		if t, _ := s.Find(context.Background(), id); t != nil {
			ret = append(ret, t)
		}
	}
	return ret, nil
}

func (s stubTagFinder) FindByName(_ context.Context, name string, nocase bool) (*models.Tag, error) {
	for _, t := range s.tags {
		if (nocase && strings.EqualFold(t.Name, name)) || (!nocase && t.Name == name) {
			return t, nil
		}
	}
	return nil, nil
}

func (s stubTagFinder) FindByNames(ctx context.Context, names []string, nocase bool) ([]*models.Tag, error) {
	var ret []*models.Tag
	for _, n := range names {
		if t, _ := s.FindByName(ctx, n, nocase); t != nil {
			ret = append(ret, t)
		}
	}
	return ret, nil
}

func (s stubTagFinder) FindByAlias(_ context.Context, alias string, nocase bool) (*models.Tag, error) {
	for _, t := range s.tags {
		if !t.Aliases.Loaded() {
			continue
		}
		for _, a := range t.Aliases.List() {
			if (nocase && strings.EqualFold(a, alias)) || (!nocase && a == alias) {
				return t, nil
			}
		}
	}
	return nil, nil
}

func (s stubTagFinder) Query(_ context.Context, _ *models.TagFilterType, _ *models.FindFilterType) ([]*models.Tag, int, error) {
	return nil, 0, nil
}

func (s stubTagFinder) GetAliases(_ context.Context, _ int) ([]string, error) {
	return nil, nil
}

func (s stubTagFinder) QueryForAutoTag(_ context.Context, _ []string) ([]*models.Tag, error) {
	return nil, nil
}

func TestPostScrapeDropsHiddenTagsAndKeepsWrongObjectTypeTags(t *testing.T) {
	finder := stubTagFinder{
		tags: []*models.Tag{
			{
				ID:              1,
				Name:            "Body Type",
				Aliases:         models.NewRelatedStrings([]string{"BodyType"}),
				HideFromPickers: true,
			},
			{
				ID:        2,
				Name:      "Performer Only",
				AppliesTo: models.NewRelatedValues([]models.TagObjectType{models.TagObjectTypePerformer}),
			},
			{
				ID:        3,
				Name:      "Scene Only",
				AppliesTo: models.NewRelatedValues([]models.TagObjectType{models.TagObjectTypeScene}),
			},
			{
				ID:   4,
				Name: "Visible",
			},
		},
	}

	makeScrapedTags := func() []*models.ScrapedTag {
		return []*models.ScrapedTag{
			{Name: "body type"},
			{Name: "BODYTYPE"},
			{Name: "Performer Only"},
			{Name: "Scene Only"},
			{Name: "Visible"},
			{Name: "Brand New"},
		}
	}

	assertFiltered := func(t *testing.T, got []*models.ScrapedTag) {
		t.Helper()
		require.Len(t, got, 4)
		assert.Equal(t, "Performer Only", got[0].Name)
		require.NotNil(t, got[0].StoredID)
		assert.Equal(t, "2", *got[0].StoredID)

		assert.Equal(t, "Scene Only", got[1].Name)
		require.NotNil(t, got[1].StoredID)
		assert.Equal(t, "3", *got[1].StoredID)

		assert.Equal(t, "Visible", got[2].Name)
		require.NotNil(t, got[2].StoredID)
		assert.Equal(t, "4", *got[2].StoredID)

		assert.Equal(t, "Brand New", got[3].Name)
		assert.Nil(t, got[3].StoredID)
	}

	pp := postScraper{
		Cache: Cache{
			repository: Repository{
				TagFinder: finder,
			},
		},
	}
	ctx := context.Background()

	t.Run("scene and related objects", func(t *testing.T) {
		existingID := "1"
		out, err := pp.postScrape(ctx, models.ScrapedScene{
			Tags:       makeScrapedTags(),
			Performers: []*models.ScrapedPerformer{{StoredID: &existingID, Tags: makeScrapedTags()}},
			Groups:     []*models.ScrapedGroup{{StoredID: &existingID, Tags: makeScrapedTags()}},
			Studio:     &models.ScrapedStudio{StoredID: &existingID, Tags: makeScrapedTags()},
		})
		require.NoError(t, err)
		scene := out.(models.ScrapedScene)
		assertFiltered(t, scene.Tags)
		assertFiltered(t, scene.Performers[0].Tags)
		assertFiltered(t, scene.Groups[0].Tags)
		assertFiltered(t, scene.Studio.Tags)
	})

	t.Run("performer", func(t *testing.T) {
		out, err := pp.postScrape(ctx, models.ScrapedPerformer{Tags: makeScrapedTags()})
		require.NoError(t, err)
		assertFiltered(t, out.(models.ScrapedPerformer).Tags)
	})

	t.Run("gallery", func(t *testing.T) {
		out, err := pp.postScrape(ctx, models.ScrapedGallery{Tags: makeScrapedTags()})
		require.NoError(t, err)
		assertFiltered(t, out.(models.ScrapedGallery).Tags)
	})

	t.Run("group", func(t *testing.T) {
		out, err := pp.postScrape(ctx, models.ScrapedGroup{Tags: makeScrapedTags()})
		require.NoError(t, err)
		assertFiltered(t, out.(models.ScrapedGroup).Tags)
	})

	t.Run("image", func(t *testing.T) {
		out, err := pp.postScrape(ctx, models.ScrapedImage{Tags: makeScrapedTags()})
		require.NoError(t, err)
		assertFiltered(t, out.(models.ScrapedImage).Tags)
	})

	t.Run("story", func(t *testing.T) {
		out, err := pp.postScrape(ctx, models.ScrapedStory{Tags: makeScrapedTags()})
		require.NoError(t, err)
		assertFiltered(t, out.(models.ScrapedStory).Tags)
	})
}

func TestFilterTagsExclusionPatterns(t *testing.T) {
	tests := []struct {
		pattern string
		tag     string
		exclude bool
	}{
		// plain patterns still ignore case, as before
		{"^solo$", "Solo", true},
		{"^SOLO$", "solo", true},
		{"^Solo$", "SOLO", true},
		// upper-case escapes keep their meaning instead of becoming their lower-case opposite
		{`^\S+$`, "OneWord", true},
		{`^\S+$`, "two words", false},
		{`^\D+$`, "abc", true},
		{`^\D+$`, "1080p", false},
		{`^\W`, "#hashtag", true},
		{`^\W`, "plain", false},
		{`\Bcam\B`, "webcams", true},
		{`\Bcam\B`, "cam", false},
		{`\PL`, "3d", true},
		{`\PL`, "plain", false},
		// (?-i) turns case back on, so patterns can ask for capital letters
		{"(?-i)BAR", "BAR", true},
		{"(?-i)BAR", "bar", false},
		{`(?-i)^\p{Lu}+$`, "VR", true},
		{`(?-i)^\p{Lu}+$`, "Vr", false},
		{`(?-i)[[:upper:]]{2}`, "4K HDR", true},
		{`(?-i)[[:upper:]]{2}`, "4k hdr", false},
		// non-ASCII names still ignore case
		{"^ÉCOLE$", "école", true},
		{"^straße$", "STRASSE", false},
		// the Turkish capital dotted I and the Kelvin sign match as before
		{"istanbul", "İstanbul", true},
		{"ISTANBUL", "İSTANBUL", true},
		{`^\w+$`, "İzmir", true},
		{`\W`, "İzmir", false},
		{`^k\b`, "K", true},
		// every branch of an alternation ignores case
		{"^FOO$|^Bar$", "foo", true},
		{"^FOO$|^Bar$", "BAR", true},
		{"^FOO$|^Bar$", "baz", false},
	}

	for _, tt := range tests {
		res := CompileExclusionRegexps([]string{tt.pattern})
		if len(res) != 1 {
			t.Fatalf("pattern %q did not compile", tt.pattern)
		}
		kept, ignored := FilterTags(res, []*models.ScrapedTag{{Name: tt.tag}})
		got := len(ignored) == 1 && len(kept) == 0
		if got != tt.exclude {
			t.Errorf("pattern %q, tag %q: excluded = %v, want %v", tt.pattern, tt.tag, got, tt.exclude)
		}
	}
}
