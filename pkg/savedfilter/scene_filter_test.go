package savedfilter

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

// The pairs in the file are from the web interface. Its test in
// savedSceneFilters.test.ts makes sure that they're up to date.
func TestSceneFilterLikeInterface(t *testing.T) {
	data, err := os.ReadFile("testdata/scene_filters.json")
	require.NoError(t, err)

	var pairs map[string]struct {
		Saved map[string]interface{} `json:"saved"`
		Sent  json.RawMessage        `json:"sent"`
	}
	require.NoError(t, json.Unmarshal(data, &pairs))
	require.Greater(t, len(pairs), 100)

	for name, pair := range pairs {
		t.Run(name, func(t *testing.T) {
			var want models.SceneFilterType
			dec := json.NewDecoder(bytes.NewReader(pair.Sent))
			dec.DisallowUnknownFields()
			require.NoError(t, dec.Decode(&want))

			got, err := SceneFilter(pair.Saved)
			require.NoError(t, err)
			assert.Equal(t, &want, got)
			assert.NotEqual(t, &models.SceneFilterType{}, got)
		})
	}
}

func TestSceneFilterOldFormats(t *testing.T) {
	for saved, sent := range map[string]string{
		`{"rating100": {"value": 60, "modifier": "GREATER_THAN"}}`:                               `{"rating100": {"value": 60, "modifier": "GREATER_THAN"}}`,
		`{"play_count": {"value": 1, "value2": 5, "modifier": "BETWEEN"}}`:                       `{"play_count": {"value": 1, "value2": 5, "modifier": "BETWEEN"}}`,
		`{"duplicated": {"value": "true", "modifier": "EQUALS"}}`:                                `{"duplicated": {"phash": true}}`,
		`{"duplicated": {"phash": true}}`:                                                        `{"duplicated": {"phash": true}}`,
		`{"created_at": {"value": "2020-01-01", "value2": "2021-01-01", "modifier": "BETWEEN"}}`: `{"created_at": {"value": "2020-01-01", "value2": "2021-01-01", "modifier": "BETWEEN"}}`,
		`{"date": {"value": "2020-01-01", "value2": "2021-01-01", "modifier": "BETWEEN"}}`:       `{"date": {"value": "2020-01-01", "value2": "2021-01-01", "modifier": "BETWEEN"}}`,
		`{"captions": {"value": "Holandés", "modifier": "INCLUDES"}}`:                            `{"captions": {"value": "nl", "modifier": "INCLUDES"}}`,
		`{"captions": {"value": "cs", "modifier": "INCLUDES"}}`:                                  `{"captions": {"value": "cs", "modifier": "INCLUDES"}}`,
		`{"stash_id_endpoint": {"value": "x-y", "modifier": "EQUALS"}}`:                          `{"stash_id_endpoint": {"endpoint": "", "stash_id": "x-y", "modifier": "EQUALS"}}`,
		`{"tags": {"value": {"items": [{"id": 5, "label": "x"}]}, "modifier": "INCLUDES"}}`:      `{"tags": {"value": ["5"], "excludes": [], "modifier": "INCLUDES"}}`,
		`{}`: `{}`,
	} {
		var in map[string]interface{}
		require.NoError(t, json.Unmarshal([]byte(saved), &in))
		var want models.SceneFilterType
		require.NoError(t, json.Unmarshal([]byte(sent), &want))

		got, err := SceneFilter(in)
		require.NoError(t, err, saved)
		assert.Equal(t, &want, got, saved)
	}
}

// Leaving out a condition would show scenes that the user has filtered out.
func TestSceneFilterRefusesUnknown(t *testing.T) {
	for _, saved := range []string{
		`{"from_the_future": {"value": "x", "modifier": "EQUALS"}}`,
		`{"title": {"value": "a", "modifier": "INCLUDES"}, "from_the_future": {"value": {"items": []}, "modifier": "INCLUDES"}}`,
		`{"OR": {"from_the_future": {"value": 1, "modifier": "EQUALS"}}}`,
		`{"ALL_OF": [{"from_the_future": {"value": 1, "modifier": "EQUALS"}}]}`,
		`{"resolution": {"value": "12k", "modifier": "EQUALS"}}`,
		`{"created_at": {"value": {"value": "yesterday"}, "modifier": "EQUALS"}}`,
		`{"title": "a"}`,
		`{"tags": {"value": [1, 2], "modifier": "INCLUDES"}}`,
		`{"file_count": {"value": {"value": 1.5}, "modifier": "EQUALS"}}`,
		// modifiers that the databases can't use for it
		`{"title": {"value": "a", "modifier": "STARTS_WITH"}}`,
		`{"title": {"value": "a", "modifier": "BETWEEN"}}`,
		`{"title": {"value": "a"}}`,
		`{"OR": {"title": {"value": "a", "modifier": "BETWEEN"}}}`,
		`{"ALL_OF": [{"NOT": {"details": {"value": "a", "modifier": "GREATER_THAN"}}}]}`,
		`{"rating100": {"value": 60, "modifier": "INCLUDES"}}`,
		`{"resolution": {"value": "1080p", "modifier": "BETWEEN"}}`,
		`{"stash_id_endpoint": {"value": "x", "modifier": "BETWEEN"}}`,
		`{"phash_distance": {"value": {"value": "abc", "distance": 0}, "modifier": "INCLUDES"}}`,
	} {
		var in map[string]interface{}
		require.NoError(t, json.Unmarshal([]byte(saved), &in))
		_, err := SceneFilter(in)
		assert.Error(t, err, saved)
	}
}
