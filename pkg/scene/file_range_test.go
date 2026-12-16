package scene

import (
	"testing"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestLinkedSecondaryFile(t *testing.T) {
	primary := &models.VideoFile{BaseFile: &models.BaseFile{ID: 1}}
	secondary := &models.VideoFile{BaseFile: &models.BaseFile{ID: 2}}
	owner := &models.Scene{
		ID:            10,
		PrimaryFileID: &primary.ID,
		Files:         models.NewRelatedVideoFiles([]*models.VideoFile{primary, secondary}),
	}
	start := 10.0
	part := &models.Scene{
		ID:            11,
		PrimaryFileID: &secondary.ID,
		StartTime:     &start,
		Files:         models.NewRelatedVideoFiles([]*models.VideoFile{secondary}),
	}

	t.Run("a new whole scene moves the secondary file", func(t *testing.T) {
		db := mocks.NewDatabase()
		db.Scene.Test(t)
		db.Scene.On("FindByFileID", mock.Anything, secondary.ID).Return([]*models.Scene{owner}, nil)
		db.Scene.On("Find", mock.Anything, 12).Return(&models.Scene{ID: 12}, nil)
		db.File.On("Find", mock.Anything, secondary.ID).Return([]models.File{secondary}, nil)
		db.File.On("IsPrimary", mock.Anything, secondary.ID).Return(false, nil)
		db.Scene.On("AssignFiles", mock.Anything, 12, []models.FileID{secondary.ID}).Return(nil).Once()

		service := Service{Repository: db.Scene, File: db.File}
		require.NoError(t, service.addFileToNewScene(t.Context(), 12, secondary.ID, false))
		db.Scene.AssertExpectations(t)
	})

	t.Run("clearing a part cannot create a second whole scene", func(t *testing.T) {
		db := mocks.NewDatabase()
		db.Scene.On("FindByFileID", mock.Anything, secondary.ID).Return([]*models.Scene{part, owner}, nil)
		service := Service{Repository: db.Scene}
		_, _, err := service.ValidateRangeUpdate(t.Context(), part, nil, nil)
		require.ErrorIs(t, err, ErrWholeFileInUse)
	})

	t.Run("import matches the owner even if a part is found first", func(t *testing.T) {
		db := mocks.NewDatabase()
		db.Scene.On("FindByFileID", mock.Anything, secondary.ID).Return([]*models.Scene{part, owner}, nil)
		importer := Importer{ReaderWriter: db.Scene, scene: models.Scene{
			Files: models.NewRelatedVideoFiles([]*models.VideoFile{secondary}),
		}}
		id, err := importer.FindExistingID(t.Context())
		require.NoError(t, err)
		require.NotNil(t, id)
		assert.Equal(t, owner.ID, *id)
	})
}
