package stashbox

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/utils"
)

type voteRequest struct {
	SceneID     string `json:"scene_id"`
	Vote        string `json:"vote"`
	Fingerprint struct {
		Hash      string `json:"hash"`
		Algorithm string `json:"algorithm"`
		Duration  int    `json:"duration"`
	} `json:"fingerprint"`
}

// wrongMatchBox is a stash-box with one scene, "box-1", that records votes.
type wrongMatchBox struct {
	fingerprints []map[string]any
	// the answer to a vote, by hash; empty is true
	answer map[string]string
	votes  []voteRequest
	finds  int
}

func (b *wrongMatchBox) client(t *testing.T) *Client {
	return newFingerprintTestClient(t, func(req fingerprintRequest) string {
		switch req.OperationName {
		case "FindSceneByID":
			b.finds++
			if b.fingerprints == nil {
				return `{"data":{"findScene":null}}`
			}
			data, _ := json.Marshal(map[string]any{"data": map[string]any{"findScene": map[string]any{"id": "box-1", "fingerprints": b.fingerprints}}})
			return string(data)
		case "SubmitFingerprint":
			var v voteRequest
			require.NoError(t, json.Unmarshal(req.Variables.Input, &v))
			b.votes = append(b.votes, v)
			if a := b.answer[v.Fingerprint.Hash]; a != "" {
				return a
			}
			return `{"data":{"submitFingerprint":true}}`
		}
		t.Errorf("unexpected request %s", req.OperationName)
		return `{}`
	})
}

func wrongMatchScene() *models.Scene {
	return &models.Scene{
		ID: 1,
		Files: models.NewRelatedVideoFiles([]*models.VideoFile{{
			Duration: 61.5,
			BaseFile: &models.BaseFile{Fingerprints: models.Fingerprints{
				{Type: models.FingerprintTypeOshash, Fingerprint: "os-1"},
				{Type: models.FingerprintTypePhash, Fingerprint: int64(1)},
				{Type: models.FingerprintTypeMD5, Fingerprint: "md5-1"},
			}},
		}}),
	}
}

func remoteFingerprint(algorithm, hash string, submissions int) map[string]any {
	return map[string]any{"algorithm": algorithm, "hash": hash, "duration": 61, "submissions": submissions}
}

func TestReportWrongMatchVotesExactFingerprints(t *testing.T) {
	phash := utils.PhashToString(1)
	box := &wrongMatchBox{fingerprints: []map[string]any{
		remoteFingerprint("OSHASH", "os-1", 2),
		remoteFingerprint("PHASH", phash, 1),
		// md5 isn't sent, and fingerprints the scene doesn't have aren't either
		remoteFingerprint("MD5", "md5-1", 3),
		remoteFingerprint("OSHASH", "os-2", 3),
	}}
	c := box.client(t)

	got := c.ReportWrongMatch(context.Background(), wrongMatchScene(), "box-1")
	assert.Empty(t, got.Note)
	assert.Equal(t, []models.ReportedFingerprint{
		{Algorithm: "OSHASH", Hash: "os-1", Duration: 61},
		{Algorithm: "PHASH", Hash: phash, Duration: 61},
	}, got.Reported)
	require.Len(t, box.votes, 2)
	for _, v := range box.votes {
		assert.Equal(t, "INVALID", v.Vote)
		assert.Equal(t, "box-1", v.SceneID)
	}

	// taking it back sends REMOVE for exactly what was reported
	box.votes = nil
	require.NoError(t, c.WithdrawReport(context.Background(), "box-1", got.Reported))
	require.Len(t, box.votes, 2)
	for i, v := range box.votes {
		assert.Equal(t, "REMOVE", v.Vote)
		assert.Equal(t, got.Reported[i].Hash, v.Fingerprint.Hash)
		assert.Equal(t, got.Reported[i].Algorithm, v.Fingerprint.Algorithm)
		assert.Equal(t, 61, v.Fingerprint.Duration)
	}
}

func TestReportWrongMatchNothingToReport(t *testing.T) {
	near := utils.PhashToString(3) // a phash two bits away
	for name, tc := range map[string]struct {
		box   *wrongMatchBox
		scene func() *models.Scene
		note  string
		finds int
	}{
		"near phash only": {
			box:   &wrongMatchBox{fingerprints: []map[string]any{remoteFingerprint("PHASH", near, 4)}},
			note:  "similar phash",
			finds: 1,
		},
		"no submissions": {
			box:   &wrongMatchBox{fingerprints: []map[string]any{remoteFingerprint("OSHASH", "os-1", 0)}},
			note:  "nothing to report",
			finds: 1,
		},
		"scene gone": {
			box:   &wrongMatchBox{},
			note:  "doesn't have this scene",
			finds: 1,
		},
		"part of a file": {
			box: &wrongMatchBox{fingerprints: []map[string]any{remoteFingerprint("OSHASH", "os-1", 2)}},
			scene: func() *models.Scene {
				s := wrongMatchScene()
				end := 10.0
				s.EndTime = &end
				return s
			},
			note: "part of a file",
		},
	} {
		t.Run(name, func(t *testing.T) {
			scene := wrongMatchScene()
			if tc.scene != nil {
				scene = tc.scene()
			}
			got := tc.box.client(t).ReportWrongMatch(context.Background(), scene, "box-1")
			assert.Empty(t, got.Reported)
			assert.Contains(t, got.Note, tc.note)
			assert.Empty(t, tc.box.votes)
			assert.Equal(t, tc.finds, tc.box.finds)
		})
	}
}

func TestReportWrongMatchFailures(t *testing.T) {
	phash := utils.PhashToString(1)
	both := []map[string]any{remoteFingerprint("OSHASH", "os-1", 2), remoteFingerprint("PHASH", phash, 1)}

	t.Run("one refused", func(t *testing.T) {
		box := &wrongMatchBox{fingerprints: both, answer: map[string]string{
			"os-1": `{"errors":[{"message":"not authorized"}],"data":null}`,
		}}
		got := box.client(t).ReportWrongMatch(context.Background(), wrongMatchScene(), "box-1")
		assert.Equal(t, []models.ReportedFingerprint{{Algorithm: "PHASH", Hash: phash, Duration: 61}}, got.Reported)
		assert.Contains(t, got.Note, "1 of 2")
		assert.Contains(t, got.Note, "not authorized")
	})

	for name, old := range map[string]string{
		"older stash-box without votes": `{"errors":[{"message":"Field \"vote\" is not defined by type \"FingerprintSubmission\"."}],"data":null}`,
		// gqlgen checks variables first, and names the field in the path
		"older gqlgen stash-box without votes": `{"errors":[{"message":"unknown field","path":["variable","input","vote"],"extensions":{"code":"GRAPHQL_VALIDATION_FAILED"}}],"data":null}`,
	} {
		t.Run(name, func(t *testing.T) {
			box := &wrongMatchBox{fingerprints: both, answer: map[string]string{"os-1": old, phash: old}}
			got := box.client(t).ReportWrongMatch(context.Background(), wrongMatchScene(), "box-1")
			assert.Empty(t, got.Reported)
			assert.Contains(t, got.Note, "doesn't accept votes")
			assert.Len(t, box.votes, 1, "stops at the first")
		})
	}

	t.Run("unknown field elsewhere is an ordinary failure", func(t *testing.T) {
		other := `{"errors":[{"message":"unknown field","path":["variable","input","other"]}],"data":null}`
		box := &wrongMatchBox{fingerprints: both, answer: map[string]string{"os-1": other}}
		got := box.client(t).ReportWrongMatch(context.Background(), wrongMatchScene(), "box-1")
		assert.Len(t, got.Reported, 1)
		assert.Contains(t, got.Note, "1 of 2")
	})

	t.Run("not confirmed", func(t *testing.T) {
		box := &wrongMatchBox{fingerprints: both, answer: map[string]string{"os-1": `{"data":{"submitFingerprint":false}}`}}
		got := box.client(t).ReportWrongMatch(context.Background(), wrongMatchScene(), "box-1")
		assert.Len(t, got.Reported, 1)
		assert.Contains(t, got.Note, "1 of 2")
	})

	t.Run("withdraw tries every vote", func(t *testing.T) {
		box := &wrongMatchBox{answer: map[string]string{"os-1": `{"errors":[{"message":"down"}],"data":null}`}}
		err := box.client(t).WithdrawReport(context.Background(), "box-1", []models.ReportedFingerprint{
			{Algorithm: "OSHASH", Hash: "os-1", Duration: 61},
			{Algorithm: "PHASH", Hash: phash, Duration: 61},
		})
		require.Error(t, err)
		assert.True(t, strings.Contains(err.Error(), "1 of 2"), err.Error())
		assert.Len(t, box.votes, 2)
	})
}
