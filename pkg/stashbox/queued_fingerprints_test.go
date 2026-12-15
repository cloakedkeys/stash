package stashbox

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stashapp/stash/pkg/models"
)

type fingerprintRequest struct {
	OperationName string `json:"operationName"`
	Variables     struct {
		Input json.RawMessage `json:"input"`
	} `json:"variables"`
}

func queuedTestScenes(n int, endpoint string) []*models.Scene {
	var ret []*models.Scene
	for i := 1; i <= n; i++ {
		ret = append(ret, &models.Scene{
			ID:       i,
			StashIDs: models.NewRelatedStashIDs([]models.StashID{{Endpoint: endpoint, StashID: fmt.Sprintf("box-%d", i)}}),
			Files: models.NewRelatedVideoFiles([]*models.VideoFile{{
				Duration: 60,
				BaseFile: &models.BaseFile{Fingerprints: models.Fingerprints{
					{Type: models.FingerprintTypeOshash, Fingerprint: fmt.Sprintf("os-%d", i)},
					{Type: models.FingerprintTypePhash, Fingerprint: int64(i)},
				}},
			}}),
		})
	}
	return ret
}

func newFingerprintTestClient(t *testing.T, handler func(req fingerprintRequest) string) *Client {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req fingerprintRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(handler(req)))
	}))
	t.Cleanup(srv.Close)
	return NewClient(models.StashBox{Endpoint: srv.URL}, MaxRequestsPerMinute(100000))
}

func TestSubmitFingerprintsBatchesAndMapsRejections(t *testing.T) {
	var batchSizes []int
	c := newFingerprintTestClient(t, func(req fingerprintRequest) string {
		var input []map[string]any
		_ = json.Unmarshal(req.Variables.Input, &input)
		batchSizes = append(batchSizes, len(input))

		var results []map[string]any
		for _, fp := range input {
			r := map[string]any{"hash": fp["hash"], "scene_id": fp["scene_id"]}
			if fp["hash"] == "os-7" {
				r["error"] = "scene not found"
			}
			results = append(results, r)
		}
		b, err := json.Marshal(map[string]any{"data": map[string]any{"submitFingerprints": results}})
		if err != nil {
			t.Errorf("encoding response: %v", err)
		}
		return string(b)
	})

	// 600 scenes x 2 fingerprints = 1200, so two batches
	rejections, err := c.SubmitQueuedFingerprints(context.Background(), queuedTestScenes(600, c.box.Endpoint))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(batchSizes) != "[1000 200]" {
		t.Errorf("batch sizes = %v, want [1000 200]", batchSizes)
	}
	if len(rejections) != 1 || rejections[0].SceneID != 7 || rejections[0].Error != "scene not found" || rejections[0].Retry {
		t.Errorf("rejections = %+v", rejections)
	}
}

func TestSubmitFingerprintsFallsBackOnOldStashBox(t *testing.T) {
	singles := 0
	c := newFingerprintTestClient(t, func(req fingerprintRequest) string {
		if req.OperationName == "SubmitFingerprints" {
			return `{"errors":[{"message":"Cannot query field \"submitFingerprints\" on type \"Mutation\"."}]}`
		}
		singles++
		return `{"data":{"submitFingerprint":true}}`
	})

	rejections, err := c.SubmitQueuedFingerprints(context.Background(), queuedTestScenes(3, c.box.Endpoint))
	if err != nil {
		t.Fatal(err)
	}
	if singles != 6 || len(rejections) != 0 {
		t.Errorf("singles = %d, rejections = %+v", singles, rejections)
	}
}

func TestSubmitFingerprintsSinglyReportsRejections(t *testing.T) {
	c := newFingerprintTestClient(t, func(req fingerprintRequest) string {
		if req.OperationName == "SubmitFingerprints" {
			return `{"errors":[{"message":"Cannot query field \"submitFingerprints\" on type \"Mutation\"."}]}`
		}
		if strings.Contains(string(req.Variables.Input), "os-2") {
			return `{"errors":[{"message":"scene not found"}]}`
		}
		return `{"data":{"submitFingerprint":true}}`
	})

	rejections, err := c.SubmitQueuedFingerprints(context.Background(), queuedTestScenes(3, c.box.Endpoint))
	if err != nil {
		t.Fatal(err)
	}
	if len(rejections) != 1 || rejections[0].SceneID != 2 || rejections[0].Error != "scene not found" || !rejections[0].Retry {
		t.Errorf("rejections = %+v", rejections)
	}
}

func TestSubmitFingerprintsSinglyAllFailingIsAnError(t *testing.T) {
	c := newFingerprintTestClient(t, func(req fingerprintRequest) string {
		if req.OperationName == "SubmitFingerprints" {
			return `{"errors":[{"message":"Cannot query field \"submitFingerprints\" on type \"Mutation\"."}]}`
		}
		return `{"errors":[{"message":"Not authorized"}]}`
	})

	if _, err := c.SubmitQueuedFingerprints(context.Background(), queuedTestScenes(2, c.box.Endpoint)); err == nil {
		t.Error("expected error")
	}
}

func TestSubmitFingerprintsReturnsTransportError(t *testing.T) {
	c := newFingerprintTestClient(t, func(req fingerprintRequest) string {
		return `{"errors":[{"message":"internal error"}]}`
	})

	if _, err := c.SubmitQueuedFingerprints(context.Background(), queuedTestScenes(1, c.box.Endpoint)); err == nil {
		t.Error("expected error")
	}
}

func TestQueuedFingerprintsSkipPartScenes(t *testing.T) {
	c := newFingerprintTestClient(t, func(req fingerprintRequest) string {
		t.Error("unexpected request for a part scene")
		return ""
	})
	scenes := queuedTestScenes(1, c.box.Endpoint)
	start := 5.0
	scenes[0].StartTime = &start
	if n := c.FingerprintCount(scenes[0]); n != 0 {
		t.Fatalf("part scene has %d fingerprints", n)
	}
	if _, err := c.SubmitQueuedFingerprints(context.Background(), scenes); err != nil {
		t.Fatal(err)
	}
}

func TestQueuedFingerprintsKeepIncompleteResponsesPending(t *testing.T) {
	c := newFingerprintTestClient(t, func(req fingerprintRequest) string {
		return `{"data":{"submitFingerprints":[]}}`
	})
	if _, err := c.SubmitQueuedFingerprints(context.Background(), queuedTestScenes(1, c.box.Endpoint)); err == nil {
		t.Fatal("an incomplete response must leave this batch pending")
	}
}

func TestQueuedFingerprintsKeepDuplicateResponsesPending(t *testing.T) {
	c := newFingerprintTestClient(t, func(req fingerprintRequest) string {
		return `{"data":{"submitFingerprints":[{"scene_id":"box-1","hash":"os-1"},{"scene_id":"box-1","hash":"os-1"}]}}`
	})
	if _, err := c.SubmitQueuedFingerprints(context.Background(), queuedTestScenes(1, c.box.Endpoint)); err == nil {
		t.Fatal("a duplicate result cannot replace the missing one")
	}
}

func TestQueuedFingerprintsRequireSingleConfirmation(t *testing.T) {
	for _, response := range []string{`{"data":{"submitFingerprint":false}}`, `{"data":{}}`} {
		t.Run(response, func(t *testing.T) {
			singles := 0
			c := newFingerprintTestClient(t, func(req fingerprintRequest) string {
				if req.OperationName == "SubmitFingerprints" {
					return `{"errors":[{"message":"Cannot query field \"submitFingerprints\" on type \"Mutation\"."}]}`
				}
				singles++
				return response
			})
			_, err := c.SubmitQueuedFingerprints(context.Background(), queuedTestScenes(1, c.box.Endpoint))
			if err == nil || singles != 1 {
				t.Fatalf("expected to stop with the chunk pending after one unconfirmed submission, singles = %d, err = %v", singles, err)
			}
		})
	}
}
