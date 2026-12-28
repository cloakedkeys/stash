package autotag

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/mocks"
)

func TestSceneDateAtPath(t *testing.T) {
	existing, _ := models.ParseDate("2001-01-01")

	for _, tt := range []struct {
		name   string
		path   string
		date   *models.Date
		locked []models.SceneLockableField
		want   string
	}{
		{"set from the name", "/videos/2020-01-05 Title.mp4", nil, nil, "2020-01-05"},
		{"has a date", "/videos/2020-01-05 Title.mp4", &existing, nil, ""},
		{"locked", "/videos/2020-01-05 Title.mp4", nil, []models.SceneLockableField{models.SceneLockableFieldDate}, ""},
		{"no date in the name", "/videos 2020-01-05/Title.mp4", nil, nil, ""},
		{"no file", "", nil, nil, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db := mocks.NewDatabase()
			db.Scene.On("GetLockedFields", mock.Anything, 1).Return(tt.locked, nil).Maybe()

			var got string
			db.Scene.On("UpdatePartial", mock.Anything, 1, mock.Anything).Run(func(args mock.Arguments) {
				partial := args.Get(2).(models.ScenePartial)
				assert.True(t, partial.Date.Set)
				got = partial.Date.Value.String()
			}).Return(&models.Scene{}, nil).Maybe()

			tagger := &Tagger{TxnManager: db}
			assert.NoError(t, tagger.SceneDateAtPath(context.Background(), &models.Scene{ID: 1, Path: tt.path, Date: tt.date}, db.Scene))
			assert.Equal(t, tt.want, got)
		})
	}
}
