package scene

import (
	"testing"

	"github.com/stashapp/stash/pkg/models"
)

func ptrFloat64(v float64) *float64 { return &v }

func TestUsesWholeFile(t *testing.T) {
	// Prepare a file ID
	var fid models.FileID = 1

	// Scene that uses the whole file (no start/end)
	sceneWhole := &models.Scene{
		PrimaryFileID: &fid,
		// StartTime and EndTime are nil by default
	}

	// Scene that uses a range within the same file
	sceneRange := &models.Scene{
		PrimaryFileID: &fid,
		StartTime:     ptrFloat64(10),
		EndTime:       ptrFloat64(20),
	}

	// Scene with a different primary file
	var otherFID models.FileID = 2
	sceneOtherFile := &models.Scene{
		PrimaryFileID: &otherFID,
	}

	// Expect sceneWhole to be recognized as using the whole file
	if !usesWholeFile(sceneWhole, fid) {
		t.Errorf("expected sceneWhole to use the whole file")
	}

	// Expect sceneRange not to be recognized as using the whole file
	if usesWholeFile(sceneRange, fid) {
		t.Errorf("expected sceneRange not to use the whole file")
	}

	// Expect sceneOtherFile not to be recognized as using the whole file for fid
	if usesWholeFile(sceneOtherFile, fid) {
		t.Errorf("expected sceneOtherFile not to use the whole file for fid")
	}
}