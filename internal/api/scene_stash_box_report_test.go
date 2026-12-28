//go:build integration

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/internal/api/loaders"
	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/txn"
)

// reportTestBox is a stash-box with one scene, "wrong", that has the local
// file's oshash. It records the votes it is sent.
type reportTestBox struct {
	mu    sync.Mutex
	votes []string
	// answer to every vote, when set
	fail bool
}

func (b *reportTestBox) serve(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			OperationName string `json:"operationName"`
			Variables     struct {
				Input struct {
					SceneID     string `json:"scene_id"`
					Vote        string `json:"vote"`
					Fingerprint struct {
						Hash string `json:"hash"`
					} `json:"fingerprint"`
				} `json:"input"`
			} `json:"variables"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		w.Header().Set("Content-Type", "application/json")
		switch req.OperationName {
		case "FindSceneByID":
			_, _ = w.Write([]byte(`{"data":{"findScene":{"id":"wrong","fingerprints":[{"algorithm":"OSHASH","hash":"os-local","duration":60,"submissions":2},{"algorithm":"PHASH","hash":"0000000000000009","duration":60,"submissions":5}]}}}`))
		case "SubmitFingerprint":
			b.mu.Lock()
			b.votes = append(b.votes, req.Variables.Input.Vote+" "+req.Variables.Input.SceneID+" "+req.Variables.Input.Fingerprint.Hash)
			b.mu.Unlock()
			if b.fail {
				_, _ = w.Write([]byte(`{"errors":[{"message":"stash-box is down"}],"data":null}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":{"submitFingerprint":true}}`))
		default:
			t.Errorf("unexpected request %s", req.OperationName)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func (b *reportTestBox) takeVotes() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	ret := b.votes
	b.votes = nil
	return ret
}

func TestSceneStashBoxMatchReport(t *testing.T) {
	ctx := context.Background()
	db := openUserDataTestDatabase(ctx, t)
	box := &reportTestBox{}
	srv := box.serve(t)
	config.GetInstance().SetInterface(config.StashBoxes, []*config.StashBoxInput{{Endpoint: srv.URL, APIKey: "key", Name: "Test box"}})

	editor := models.User{Username: "editor", Roles: models.Roles{models.RoleEnumModify}}
	scene := models.NewScene()
	require.NoError(t, txn.WithTxn(ctx, db, func(ctx context.Context) error {
		if err := db.User().Create(ctx, &editor, ""); err != nil {
			return err
		}
		folder := &models.Folder{Path: t.TempDir()}
		if err := db.Folder().Create(ctx, folder); err != nil {
			return err
		}
		f := &models.VideoFile{BaseFile: &models.BaseFile{
			Basename: "a.mp4", ParentFolderID: folder.ID,
			Fingerprints: models.Fingerprints{{Type: models.FingerprintTypeOshash, Fingerprint: "os-local"}},
		}, Format: "mp4", Width: 1, Height: 1, Duration: 60}
		if err := db.File().Create(ctx, f); err != nil {
			return err
		}
		return db.Scene().Create(ctx, &scene, []models.FileID{f.ID})
	}))
	gql := loaders.Middleware{Repository: db.Repository()}.Middleware(newTestGraphQLServer(&Resolver{repository: db.Repository()}))
	request := func(query string) map[string]any {
		t.Helper()
		var ret map[string]any
		require.NoError(t, json.Unmarshal([]byte(customFieldsRequest(t, gql, editor, query, `{}`)), &ret))
		return ret
	}
	id := `"` + strconv.Itoa(scene.ID) + `"`
	reject := func(stashID string, report string) map[string]any {
		return request(`mutation { sceneStashBoxMatchReject(input:{scene_id:` + id + `,stash_box_endpoint:"` + srv.URL + `",stash_id:"` + stashID + `"` + report + `}) { rejection { stash_id reported } reported_count report_note } }`)
	}
	restore := func(stashID string, withdraw string) map[string]any {
		return request(`mutation { sceneStashBoxMatchRestore(input:{scene_id:` + id + `,stash_box_endpoint:"` + srv.URL + `",stash_id:"` + stashID + `"` + withdraw + `}) }`)
	}
	result := func(body map[string]any) map[string]any {
		t.Helper()
		require.Nil(t, body["errors"], body)
		return body["data"].(map[string]any)["sceneStashBoxMatchReject"].(map[string]any)
	}

	// nothing is sent unless asked
	got := result(reject("wrong", ""))
	assert.Equal(t, map[string]any{"rejection": map[string]any{"stash_id": "wrong", "reported": false}, "reported_count": 0.0, "report_note": nil}, got)
	assert.Empty(t, box.takeVotes())

	// restoring a match that wasn't reported sends nothing
	assert.Equal(t, map[string]any{"data": map[string]any{"sceneStashBoxMatchRestore": true}}, restore("wrong", ""))
	assert.Empty(t, box.takeVotes())

	// only the exact fingerprint is reported, and only it is taken back
	got = result(reject("wrong", ",report:true"))
	assert.Equal(t, map[string]any{"rejection": map[string]any{"stash_id": "wrong", "reported": true}, "reported_count": 1.0, "report_note": nil}, got)
	assert.Equal(t, []string{"INVALID wrong os-local"}, box.takeVotes())
	assert.Equal(t, map[string]any{"data": map[string]any{"sceneStashBoxMatchRestore": true}}, restore("wrong", ""))
	assert.Equal(t, []string{"REMOVE wrong os-local"}, box.takeVotes())

	// a restore can keep the votes
	result(reject("wrong", ",report:true"))
	box.takeVotes()
	assert.Equal(t, map[string]any{"data": map[string]any{"sceneStashBoxMatchRestore": true}}, restore("wrong", ",withdraw_report:false"))
	assert.Empty(t, box.takeVotes())

	// a failed report still saves the rejection, and says why
	box.fail = true
	got = result(reject("wrong", ",report:true"))
	assert.Equal(t, map[string]any{"stash_id": "wrong", "reported": false}, got["rejection"])
	assert.Equal(t, 0.0, got["reported_count"])
	assert.Contains(t, got["report_note"], "stash-box is down")
	box.takeVotes()

	// a failed withdrawal still restores the match, and says so
	box.fail = false
	result(reject("other", ",report:true"))
	box.fail = true
	body := restore("other", "")
	assert.Equal(t, map[string]any{"sceneStashBoxMatchRestore": true}, body["data"])
	require.NotNil(t, body["errors"])
	assert.Contains(t, body["errors"].([]any)[0].(map[string]any)["message"], "couldn't be taken back")
	assert.Equal(t, []string{"INVALID other os-local", "REMOVE other os-local"}, box.takeVotes())
	list := request(`{ findScene(id:` + id + `) { rejected_stash_box_matches { stash_id reported } } }`)
	assert.Equal(t, []any{map[string]any{"stash_id": "wrong", "reported": false}}, list["data"].(map[string]any)["findScene"].(map[string]any)["rejected_stash_box_matches"])

	// a stash-box that isn't set up can't be reported to
	got = result(request(`mutation { sceneStashBoxMatchReject(input:{scene_id:` + id + `,stash_box_endpoint:"https://unknown.example",stash_id:"x",report:true}) { rejection { stash_id reported } reported_count report_note } }`))
	assert.Contains(t, got["report_note"], "isn't set up")
	assert.Empty(t, box.takeVotes())
}
