package stashbox

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

func TestFindSceneUpdateInfo(t *testing.T) {
	var request, apiKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		request, apiKey = string(body), r.Header.Get("ApiKey")
		answer := `{"data":{"findScene":null}}`
		switch {
		case strings.Contains(request, `"id":"known"`):
			answer = `{"data":{"findScene":{"updated":"2025-02-03T04:05:06.789Z","deleted":true}}}`
		case strings.Contains(request, `"id":"broken"`):
			answer = `{"errors":[{"message":"not now"}],"data":null}`
		}
		if strings.Contains(request, `"id":"down"`) {
			http.Error(w, "<html>Bad gateway</html>", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, answer)
	}))
	defer server.Close()
	client := NewClient(models.StashBox{Endpoint: server.URL, APIKey: "key", MaxRequestsPerMinute: 60000})
	ctx := context.Background()

	info, err := client.FindSceneUpdateInfo(ctx, "known")
	require.NoError(t, err)
	require.NotNil(t, info)
	assert.True(t, info.Updated.Equal(time.Date(2025, 2, 3, 4, 5, 6, 789000000, time.UTC)))
	assert.True(t, info.Deleted)
	assert.Equal(t, "key", apiKey)
	assert.NotContains(t, request, "fingerprints", "a small request")

	info, err = client.FindSceneUpdateInfo(ctx, "missing")
	require.NoError(t, err)
	assert.Nil(t, info)

	_, err = client.FindSceneUpdateInfo(ctx, "broken")
	require.EqualError(t, err, "not now")

	_, err = client.FindSceneUpdateInfo(ctx, "down")
	require.EqualError(t, err, "the stash-box answered with status 502")
}
