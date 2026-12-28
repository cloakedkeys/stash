package api

import (
	"context"
	"database/sql"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stashapp/stash/internal/api/loaders"
	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/hash/md5"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/mocks"
	"github.com/stashapp/stash/pkg/utils"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// DF-7: /performer/{id}/image?kind= serves the first other picture of that
// kind, or else the main picture as without the kind.
func TestPerformerImageRouteKind(t *testing.T) {
	cfg := config.InitializeEmpty()
	db := mocks.NewDatabase()
	db.Performer.On("Find", mock.Anything, 1).Return(&models.Performer{ID: 1, Name: "one"}, nil)
	db.Performer.On("GetImageByKind", mock.Anything, 1, "face").Return([]byte("face picture"), nil)
	db.Performer.On("GetImageByKind", mock.Anything, 1, "back").Return(nil, nil)
	db.Performer.On("GetImage", mock.Anything, 1).Return([]byte("main picture"), nil)
	rs := performerRoutes{routes: routes{txnManager: db.Repository().TxnManager}, performerFinder: db.Performer, sfwConfig: cfg}
	for _, tc := range []struct{ path, want string }{
		{"/1/image?kind=face", "face picture"},
		{"/1/image?kind=face&t=abc", "face picture"},
		{"/1/image?kind=back", "main picture"},
		{"/1/image", "main picture"},
		{"/1/image?kind=", "main picture"},
	} {
		w := httptest.NewRecorder()
		rs.Routes().ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		require.Equal(t, 200, w.Code, tc.path)
		require.Equal(t, tc.want, w.Body.String(), tc.path)
	}
	// default=true still never reads the main picture, but a kind is looked for
	w := httptest.NewRecorder()
	rs.Routes().ServeHTTP(w, httptest.NewRequest("GET", "/1/image?kind=face&default=true", nil))
	require.Equal(t, "face picture", w.Body.String())
	db.Performer.AssertNumberOfCalls(t, "GetImage", 3)
	w = httptest.NewRecorder()
	rs.Routes().ServeHTTP(w, httptest.NewRequest("GET", "/1/image?kind=back&default=true", nil))
	require.NotEqual(t, "main picture", w.Body.String())
	require.NotEmpty(t, w.Body.String())
	db.Performer.AssertNumberOfCalls(t, "GetImage", 3)
}

func TestPerformerImageKindMutations(t *testing.T) {
	svg := []byte(`<svg><title>face</title></svg>`)
	image := `data:image/svg+xml;base64,` + utils.GetBase64StringFromData(svg)
	face := "face"
	t.Run("add with a kind", func(t *testing.T) {
		db := mocks.NewDatabase()
		r := newResolver(db)
		db.Performer.On("Find", mock.Anything, 1).Return(&models.Performer{ID: 1}, nil)
		db.Performer.On("AddAlternateImage", mock.Anything, 1, svg).Return(true, nil).Once()
		db.Performer.On("SetAlternateImageKind", mock.Anything, 1, md5.FromBytes(svg), &face).Return(nil).Once()
		db.Performer.On("UpdatePartial", mock.Anything, 1, mock.Anything).Return(&models.Performer{ID: 1}, nil).Once()
		_, err := r.Mutation().PerformerImageAdd(context.Background(), "1", image, &face)
		require.NoError(t, err)
		db.AssertExpectations(t)
	})
	t.Run("add a picture it already has keeps its kind", func(t *testing.T) {
		db := mocks.NewDatabase()
		r := newResolver(db)
		db.Performer.On("Find", mock.Anything, 1).Return(&models.Performer{ID: 1}, nil)
		db.Performer.On("AddAlternateImage", mock.Anything, 1, svg).Return(false, nil).Once()
		db.Performer.On("UpdatePartial", mock.Anything, 1, mock.Anything).Return(&models.Performer{ID: 1}, nil).Once()
		_, err := r.Mutation().PerformerImageAdd(context.Background(), "1", image, &face)
		require.NoError(t, err)
		db.AssertExpectations(t)
	})
	t.Run("add refuses a kind before reading the picture", func(t *testing.T) {
		db := mocks.NewDatabase()
		r := newResolver(db)
		bad := "face!"
		_, err := r.Mutation().PerformerImageAdd(context.Background(), "1", "http://127.0.0.1:1/never", &bad)
		require.ErrorContains(t, err, "kind")
		db.AssertExpectations(t)
	})
	t.Run("set kind", func(t *testing.T) {
		db := mocks.NewDatabase()
		r := newResolver(db)
		hooks := &performerImageHooks{}
		r.hookExecutor = hooks
		checksum := strings.Repeat("a", 32)
		db.Performer.On("Find", mock.Anything, 1).Return(&models.Performer{ID: 1}, nil)
		db.Performer.On("SetAlternateImageKind", mock.Anything, 1, checksum, &face).Return(nil).Once()
		db.Performer.On("UpdatePartial", mock.Anything, 1, mock.Anything).Return(&models.Performer{ID: 1}, nil).Once()
		_, err := r.Mutation().PerformerImageSetKind(context.Background(), "1", checksum, &face)
		require.NoError(t, err)
		require.Equal(t, 1, hooks.calls)
		require.Contains(t, hooks.fields, "alternate_images")
		db.AssertExpectations(t)
	})
	t.Run("set kind of a foreign checksum", func(t *testing.T) {
		db := mocks.NewDatabase()
		r := newResolver(db)
		db.Performer.On("Find", mock.Anything, 2).Return(&models.Performer{ID: 2}, nil)
		db.Performer.On("SetAlternateImageKind", mock.Anything, 2, "foreign", &face).Return(sql.ErrNoRows).Once()
		_, err := r.Mutation().PerformerImageSetKind(context.Background(), "2", "foreign", &face)
		require.ErrorContains(t, err, "does not belong to performer 2")
		db.AssertExpectations(t)
	})
	t.Run("needs MODIFY", func(t *testing.T) {
		db := mocks.NewDatabase()
		srv := newTestGraphQLServer(newResolver(db))
		body := performerImageQuery(t, srv, `mutation { performerImageSetKind(id:"1", checksum:"`+strings.Repeat("a", 32)+`", kind:"face") { id } }`, models.RoleEnumRead)
		require.Contains(t, body, "unauthorized")
		db.AssertExpectations(t)
	})
	t.Run("alternate_images has the kind", func(t *testing.T) {
		db := mocks.NewDatabase()
		r := newResolver(db)
		h := loaders.Middleware{Repository: r.repository}.Middleware(newTestGraphQLServer(r))
		db.Performer.On("Find", mock.Anything, 1).Return(&models.Performer{ID: 1}, nil)
		db.Performer.On("GetAlternateImagesBulk", mock.Anything, []int{1}).Return([][]models.PerformerImage{{{Checksum: "a"}, {Checksum: "b", Kind: &face}}}, nil)
		body := performerImageQuery(t, h, `{ findPerformer(id:"1") { alternate_images { checksum kind } } }`, models.RoleEnumRead)
		require.Contains(t, body, `"alternate_images":[{"checksum":"a","kind":null},{"checksum":"b","kind":"face"}]`)
	})
}
