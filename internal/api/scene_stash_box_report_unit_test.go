package api

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/mocks"
	"github.com/stashapp/stash/pkg/stashbox"
)

type fakeReporter struct {
	report stashbox.WrongMatchReport
}

func (f fakeReporter) ReportWrongMatch(context.Context, *models.Scene, string) stashbox.WrongMatchReport {
	return f.report
}

func (f fakeReporter) WithdrawReport(context.Context, string, []models.ReportedFingerprint) error {
	return nil
}

// The match is restored while the votes are being sent: they can't be
// recorded, and the note says so.
func TestSceneStashBoxMatchRejectRestoredMeanwhile(t *testing.T) {
	const endpoint, stashID = "https://box/graphql", "wrong"
	previous := stashBoxReporterFor
	t.Cleanup(func() { stashBoxReporterFor = previous })
	stashBoxReporterFor = func(string) (stashBoxReporter, error) {
		return fakeReporter{stashbox.WrongMatchReport{
			Reported: []models.ReportedFingerprint{{Algorithm: "OSHASH", Hash: "os", Duration: 60}},
			Note:     "1 of 2 fingerprints couldn't be reported.",
		}}, nil
	}

	db := mocks.NewDatabase()
	qb := db.Scene
	qb.On("Find", mock.Anything, 1).Return(&models.Scene{ID: 1}, nil)
	qb.On("GetStashIDs", mock.Anything, 1).Return([]models.StashID{}, nil)
	qb.On("RejectStashBoxMatch", mock.Anything, 1, endpoint, stashID).Return(nil)
	qb.On("GetFiles", mock.Anything, 1).Return([]*models.VideoFile{}, nil)
	qb.On("GetManyStashBoxRejections", mock.Anything, []int{1}).Return([][]models.StashBoxRejection{{{Endpoint: endpoint, StashID: stashID}}}, nil)
	qb.On("SetStashBoxMatchReport", mock.Anything, 1, endpoint, stashID, mock.Anything).Return(false, nil)

	report := true
	ret, err := newResolver(db).Mutation().SceneStashBoxMatchReject(context.Background(), SceneStashBoxRejectInput{
		SceneID: "1", StashBoxEndpoint: endpoint, StashID: stashID, Report: &report,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, ret.ReportedCount)
	require.NotNil(t, ret.ReportNote)
	assert.Contains(t, *ret.ReportNote, "1 of 2")
	assert.Contains(t, *ret.ReportNote, "weren't recorded")
	qb.AssertExpectations(t)
}
