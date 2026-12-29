//go:build integration

package database_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

const nullSortToken = "nullsortordertoken"

func mustParseDate(t *testing.T, v string) *models.Date {
	t.Helper()
	d, err := models.ParseDate(v)
	require.NoError(t, err)
	return &d
}

// Items missing a sorted value come last in both ascending and descending order
// on both SQLite and PostgreSQL (#2507).
func TestNullSortOrderSingleSort(t *testing.T) {
	asc, desc := models.SortDirectionEnumAsc, models.SortDirectionEnumDesc
	perPage := models.PerPageAll
	q := nullSortToken

	type sortCase struct {
		name string
		sort string
		// setup creates high, empty, and low (in that order, so ID order differs
		// from both ASC and DESC) and returns (low, high, empty).
		setup func(t *testing.T, ctx context.Context) (low, high, empty int)
		query func(t *testing.T, ctx context.Context, find *models.FindFilterType) []int
	}

	queryScenes := func(t *testing.T, ctx context.Context, find *models.FindFilterType) []int {
		find.Q = &q
		find.PerPage = &perPage
		r, err := db.Scene().Query(ctx, models.SceneQueryOptions{QueryOptions: models.QueryOptions{FindFilter: find}})
		require.NoError(t, err)
		return r.IDs
	}

	queryAudios := func(t *testing.T, ctx context.Context, find *models.FindFilterType) []int {
		find.Q = &q
		find.PerPage = &perPage
		r, err := db.Audio().Query(ctx, models.AudioQueryOptions{QueryOptions: models.QueryOptions{FindFilter: find}})
		require.NoError(t, err)
		return r.IDs
	}

	queryImages := func(t *testing.T, ctx context.Context, find *models.FindFilterType) []int {
		find.Q = &q
		find.PerPage = &perPage
		r, err := db.Image().Query(ctx, models.ImageQueryOptions{QueryOptions: models.QueryOptions{FindFilter: find}})
		require.NoError(t, err)
		return r.IDs
	}

	queryGalleries := func(t *testing.T, ctx context.Context, find *models.FindFilterType) []int {
		find.Q = &q
		find.PerPage = &perPage
		r, _, err := db.Gallery().Query(ctx, nil, find)
		require.NoError(t, err)
		return sortedIDs(r, func(g *models.Gallery) int { return g.ID })
	}

	queryGroups := func(t *testing.T, ctx context.Context, find *models.FindFilterType) []int {
		find.Q = &q
		find.PerPage = &perPage
		r, _, err := db.Group().Query(ctx, nil, find)
		require.NoError(t, err)
		return sortedIDs(r, func(g *models.Group) int { return g.ID })
	}

	queryPerformers := func(t *testing.T, ctx context.Context, find *models.FindFilterType) []int {
		find.Q = &q
		find.PerPage = &perPage
		r, _, err := db.Performer().Query(ctx, nil, find)
		require.NoError(t, err)
		return sortedIDs(r, func(p *models.Performer) int { return p.ID })
	}

	queryStudios := func(t *testing.T, ctx context.Context, find *models.FindFilterType) []int {
		find.Q = &q
		find.PerPage = &perPage
		r, _, err := db.Studio().Query(ctx, nil, find)
		require.NoError(t, err)
		return sortedIDs(r, func(s *models.Studio) int { return s.ID })
	}

	queryTags := func(t *testing.T, ctx context.Context, find *models.FindFilterType) []int {
		find.Q = &q
		find.PerPage = &perPage
		r, _, err := db.Tag().Query(ctx, nil, find)
		require.NoError(t, err)
		return sortedIDs(r, func(tag *models.Tag) int { return tag.ID })
	}

	queryStories := func(t *testing.T, ctx context.Context, find *models.FindFilterType) []int {
		find.Q = &q
		find.PerPage = &perPage
		r, err := db.Story().Query(ctx, models.StoryQueryOptions{QueryOptions: models.QueryOptions{FindFilter: find}})
		require.NoError(t, err)
		return r.IDs
	}

	queryMarkers := func(t *testing.T, ctx context.Context, find *models.FindFilterType) []int {
		find.Q = &q
		find.PerPage = &perPage
		r, _, err := db.SceneMarker().Query(ctx, nil, find)
		require.NoError(t, err)
		return sortedIDs(r, func(m *models.SceneMarker) int { return m.ID })
	}

	cases := []sortCase{
		{
			name: "scene date",
			sort: "date",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makeScene := func(title string, date *models.Date) int {
					s := models.NewScene()
					s.Title = nullSortToken + " " + title
					s.Date = date
					require.NoError(t, db.Scene().Create(ctx, &s, nil))
					return s.ID
				}
				high := makeScene("b", mustParseDate(t, "2022-05-01"))
				empty := makeScene("c", nil)
				low := makeScene("a", mustParseDate(t, "2020-05-01"))
				return low, high, empty
			},
			query: queryScenes,
		},
		{
			name: "scene studio",
			sort: "studio",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makeStudio := func(suffix string) *int {
					st := &models.Studio{Name: "studio-" + suffix}
					require.NoError(t, db.Studio().Create(ctx, &models.CreateStudioInput{Studio: st}))
					return &st.ID
				}
				makeScene := func(title string, studioID *int) int {
					s := models.NewScene()
					s.Title = nullSortToken + " " + title
					s.StudioID = studioID
					require.NoError(t, db.Scene().Create(ctx, &s, nil))
					return s.ID
				}
				stA := makeStudio("alpha")
				stB := makeStudio("bravo")
				high := makeScene("b", stB)
				empty := makeScene("c", nil)
				low := makeScene("a", stA)
				return low, high, empty
			},
			query: queryScenes,
		},
		{
			name: "scene rating",
			sort: "rating",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makeScene := func(title string, rating *int) int {
					s := models.NewScene()
					s.Title = nullSortToken + " " + title
					s.Rating = rating
					require.NoError(t, db.Scene().Create(ctx, &s, nil))
					return s.ID
				}
				rLow, rHigh := 20, 80
				high := makeScene("b", &rHigh)
				empty := makeScene("c", nil)
				low := makeScene("a", &rLow)
				return low, high, empty
			},
			query: queryScenes,
		},
		{
			name: "scene code",
			sort: "code",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makeScene := func(title, code string) int {
					s := models.NewScene()
					s.Title = nullSortToken + " " + title
					s.Code = code
					require.NoError(t, db.Scene().Create(ctx, &s, nil))
					return s.ID
				}
				high := makeScene("b", "CODE-B")
				empty := makeScene("c", "")
				low := makeScene("a", "CODE-A")
				return low, high, empty
			},
			query: queryScenes,
		},
		{
			name: "scene perceptual_similarity",
			sort: "perceptual_similarity",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makeSceneWithPhash := func(title string, phash *int64) int {
					var fileIDs []models.FileID
					if phash != nil {
						vf := &models.VideoFile{
							BaseFile: &models.BaseFile{
								Path:           getFilePath(folderIdxWithSceneFiles, "nullsort_"+title+".mp4"),
								Basename:       "nullsort_" + title + ".mp4",
								ParentFolderID: folderIDs[folderIdxWithSceneFiles],
								Size:           1000,
								Fingerprints: []models.Fingerprint{
									{Type: models.FingerprintTypePhash, Fingerprint: *phash},
								},
							},
							Duration: 10,
							Width:    640,
							Height:   480,
						}
						require.NoError(t, db.File().Create(ctx, vf))
						fileIDs = []models.FileID{vf.ID}
					}
					s := models.NewScene()
					s.Title = nullSortToken + " " + title
					require.NoError(t, db.Scene().Create(ctx, &s, fileIDs))
					return s.ID
				}
				pLow, pHigh := int64(100), int64(900)
				high := makeSceneWithPhash("b", &pHigh)
				empty := makeSceneWithPhash("c", nil)
				low := makeSceneWithPhash("a", &pLow)
				return low, high, empty
			},
			query: queryScenes,
		},
		{
			name: "scene title",
			sort: "title",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makeScene := func(title string) int {
					s := models.NewScene()
					s.Title = title
					s.Details = nullSortToken
					require.NoError(t, db.Scene().Create(ctx, &s, nil))
					return s.ID
				}
				high := makeScene("Bravo")
				empty := makeScene("")
				low := makeScene("Alpha")
				return low, high, empty
			},
			query: queryScenes,
		},
		{
			name: "performer height",
			sort: "height",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makePerformer := func(suffix string, height *int) int {
					p := models.NewPerformer()
					p.Name = nullSortToken + " " + suffix
					p.Height = height
					require.NoError(t, db.Performer().Create(ctx, &models.CreatePerformerInput{Performer: &p}))
					return p.ID
				}
				hLow, hHigh := 160, 185
				high := makePerformer("b", &hHigh)
				empty := makePerformer("c", nil)
				low := makePerformer("a", &hLow)
				return low, high, empty
			},
			query: queryPerformers,
		},
		{
			name: "performer latest_scene",
			sort: "latest_scene",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makePerformerWithSceneDate := func(suffix string, date *models.Date) int {
					p := models.NewPerformer()
					p.Name = nullSortToken + " " + suffix
					require.NoError(t, db.Performer().Create(ctx, &models.CreatePerformerInput{Performer: &p}))
					if date != nil {
						s := models.NewScene()
						s.Date = date
						s.PerformerIDs = models.NewRelatedIDs([]int{p.ID})
						require.NoError(t, db.Scene().Create(ctx, &s, nil))
					}
					return p.ID
				}
				high := makePerformerWithSceneDate("b", mustParseDate(t, "2023-01-01"))
				empty := makePerformerWithSceneDate("c", nil)
				low := makePerformerWithSceneDate("a", mustParseDate(t, "2021-01-01"))
				return low, high, empty
			},
			query: queryPerformers,
		},
		{
			name: "performer last_played_at",
			sort: "last_played_at",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makePerformerWithPlay := func(suffix string, playedAt *time.Time) int {
					p := models.NewPerformer()
					p.Name = nullSortToken + " " + suffix
					require.NoError(t, db.Performer().Create(ctx, &models.CreatePerformerInput{Performer: &p}))
					if playedAt != nil {
						s := models.NewScene()
						s.PerformerIDs = models.NewRelatedIDs([]int{p.ID})
						require.NoError(t, db.Scene().Create(ctx, &s, nil))
						_, err := db.Scene().AddViews(ctx, s.ID, []time.Time{*playedAt})
						require.NoError(t, err)
					}
					return p.ID
				}
				tLow := time.Date(2022, 1, 1, 12, 0, 0, 0, time.UTC)
				tHigh := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
				high := makePerformerWithPlay("b", &tHigh)
				empty := makePerformerWithPlay("c", nil)
				low := makePerformerWithPlay("a", &tLow)
				return low, high, empty
			},
			query: queryPerformers,
		},
		{
			name: "studio latest_scene",
			sort: "latest_scene",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makeStudioWithSceneDate := func(suffix string, date *models.Date) int {
					st := &models.Studio{Name: nullSortToken + " " + suffix}
					require.NoError(t, db.Studio().Create(ctx, &models.CreateStudioInput{Studio: st}))
					if date != nil {
						s := models.NewScene()
						s.StudioID = &st.ID
						s.Date = date
						require.NoError(t, db.Scene().Create(ctx, &s, nil))
					}
					return st.ID
				}
				high := makeStudioWithSceneDate("b", mustParseDate(t, "2023-06-01"))
				empty := makeStudioWithSceneDate("c", nil)
				low := makeStudioWithSceneDate("a", mustParseDate(t, "2020-06-01"))
				return low, high, empty
			},
			query: queryStudios,
		},
		{
			name: "studio rating",
			sort: "rating",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makeStudio := func(suffix string, rating *int) int {
					st := &models.Studio{Name: nullSortToken + " " + suffix, Rating: rating}
					require.NoError(t, db.Studio().Create(ctx, &models.CreateStudioInput{Studio: st}))
					return st.ID
				}
				rLow, rHigh := 30, 90
				high := makeStudio("b", &rHigh)
				empty := makeStudio("c", nil)
				low := makeStudio("a", &rLow)
				return low, high, empty
			},
			query: queryStudios,
		},
		{
			name: "tag rating",
			sort: "rating",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makeTag := func(suffix string, rating *int) int {
					tag := &models.Tag{Name: nullSortToken + " " + suffix, Rating: rating}
					require.NoError(t, db.Tag().Create(ctx, &models.CreateTagInput{Tag: tag}))
					return tag.ID
				}
				rLow, rHigh := 25, 75
				high := makeTag("b", &rHigh)
				empty := makeTag("c", nil)
				low := makeTag("a", &rLow)
				return low, high, empty
			},
			query: queryTags,
		},
		{
			name: "gallery date",
			sort: "date",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makeGallery := func(suffix string, date *models.Date) int {
					g := models.NewGallery()
					g.Title = nullSortToken + " " + suffix
					g.Date = date
					require.NoError(t, db.Gallery().Create(ctx, &models.CreateGalleryInput{Gallery: &g}))
					return g.ID
				}
				high := makeGallery("b", mustParseDate(t, "2023-02-01"))
				empty := makeGallery("c", nil)
				low := makeGallery("a", mustParseDate(t, "2021-02-01"))
				return low, high, empty
			},
			query: queryGalleries,
		},
		{
			name: "image resolution",
			sort: "resolution",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makeImage := func(suffix string, size *int) int {
					var fileIDs []models.FileID
					if size != nil {
						imf := &models.ImageFile{
							BaseFile: &models.BaseFile{
								Path:           getFilePath(folderIdxWithImageFiles, "nullsort_"+suffix+".jpg"),
								Basename:       "nullsort_" + suffix + ".jpg",
								ParentFolderID: folderIDs[folderIdxWithImageFiles],
							},
							Width:  *size,
							Height: *size,
						}
						require.NoError(t, db.File().Create(ctx, imf))
						fileIDs = []models.FileID{imf.ID}
					}
					img := models.NewImage()
					img.Title = nullSortToken + " " + suffix
					require.NoError(t, db.Image().Create(ctx, &models.CreateImageInput{Image: &img, FileIDs: fileIDs}))
					return img.ID
				}
				sLow, sHigh := 480, 1080
				high := makeImage("b", &sHigh)
				empty := makeImage("c", nil)
				low := makeImage("a", &sLow)
				return low, high, empty
			},
			query: queryImages,
		},
		{
			name: "image title",
			sort: "title",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makeImage := func(title string) int {
					img := models.NewImage()
					img.Title = title
					img.Details = nullSortToken
					require.NoError(t, db.Image().Create(ctx, &models.CreateImageInput{Image: &img}))
					return img.ID
				}
				high := makeImage("Bravo")
				empty := makeImage("")
				low := makeImage("Alpha")
				return low, high, empty
			},
			query: queryImages,
		},
		{
			name: "group duration",
			sort: "duration",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makeGroup := func(suffix string, dur *int) int {
					g := models.NewGroup()
					g.Name = nullSortToken + " " + suffix
					g.Duration = dur
					require.NoError(t, db.Group().Create(ctx, &g))
					return g.ID
				}
				dLow, dHigh := 60, 180
				high := makeGroup("b", &dHigh)
				empty := makeGroup("c", nil)
				low := makeGroup("a", &dLow)
				return low, high, empty
			},
			query: queryGroups,
		},
		{
			name: "audio date",
			sort: "date",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makeAudio := func(suffix string, date *models.Date) int {
					a := models.NewAudio()
					a.Title = nullSortToken + " " + suffix
					a.Date = date
					require.NoError(t, db.Audio().Create(ctx, &a, nil))
					return a.ID
				}
				high := makeAudio("b", mustParseDate(t, "2023-03-01"))
				empty := makeAudio("c", nil)
				low := makeAudio("a", mustParseDate(t, "2021-03-01"))
				return low, high, empty
			},
			query: queryAudios,
		},
		{
			name: "audio title",
			sort: "title",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makeAudio := func(title string) int {
					a := models.NewAudio()
					a.Title = title
					a.Details = nullSortToken
					require.NoError(t, db.Audio().Create(ctx, &a, nil))
					return a.ID
				}
				high := makeAudio("Bravo")
				empty := makeAudio("")
				low := makeAudio("Alpha")
				return low, high, empty
			},
			query: queryAudios,
		},
		{
			name: "story author",
			sort: "author",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				makeStory := func(suffix, author string) int {
					s := models.NewStory()
					s.Title = nullSortToken + " " + suffix
					s.Author = author
					require.NoError(t, db.Story().Create(ctx, &s, nil))
					return s.ID
				}
				high := makeStory("b", "Bravo Author")
				empty := makeStory("c", "")
				low := makeStory("a", "Alpha Author")
				return low, high, empty
			},
			query: queryStories,
		},
		{
			name: "scene_marker duration",
			sort: "duration",
			setup: func(t *testing.T, ctx context.Context) (int, int, int) {
				scene := models.NewScene()
				require.NoError(t, db.Scene().Create(ctx, &scene, nil))
				tag := &models.Tag{Name: "nullsort marker tag"}
				require.NoError(t, db.Tag().Create(ctx, &models.CreateTagInput{Tag: tag}))

				makeMarker := func(suffix string, endSeconds *float64) int {
					m := models.NewSceneMarker()
					m.Title = nullSortToken + " " + suffix
					m.SceneID = scene.ID
					m.PrimaryTagID = tag.ID
					m.Seconds = 10
					m.EndSeconds = endSeconds
					require.NoError(t, db.SceneMarker().Create(ctx, &m))
					return m.ID
				}
				eLow, eHigh := 20.0, 50.0
				high := makeMarker("b", &eHigh)
				empty := makeMarker("c", nil)
				low := makeMarker("a", &eLow)
				return low, high, empty
			},
			query: queryMarkers,
		},
	}

	for _, tc := range cases {
		runWithRollbackTxn(t, tc.name, func(t *testing.T, ctx context.Context) {
			low, high, empty := tc.setup(t, ctx)

			sort := tc.sort
			assert.Equal(t, []int{low, high, empty}, tc.query(t, ctx, &models.FindFilterType{Sort: &sort, Direction: &asc}), "ASC")
			assert.Equal(t, []int{high, low, empty}, tc.query(t, ctx, &models.FindFilterType{Sort: &sort, Direction: &desc}), "DESC")
		})
	}
}

func TestNullSortOrderMultiSort(t *testing.T) {
	asc, desc := models.SortDirectionEnumAsc, models.SortDirectionEnumDesc

	runWithRollbackTxn(t, "nullable primary and secondary keys", func(t *testing.T, ctx context.Context) {
		stA := &models.Studio{Name: "nullsort-multi-alpha"}
		require.NoError(t, db.Studio().Create(ctx, &models.CreateStudioInput{Studio: stA}))
		stB := &models.Studio{Name: "nullsort-multi-bravo"}
		require.NoError(t, db.Studio().Create(ctx, &models.CreateStudioInput{Studio: stB}))

		d20 := mustParseDate(t, "2020-01-01")
		d21 := mustParseDate(t, "2021-01-01")

		makeScene := func(label string, studioID *int, date *models.Date) int {
			s := models.NewScene()
			s.Title = nullSortToken + " " + label
			s.StudioID = studioID
			s.Date = date
			require.NoError(t, db.Scene().Create(ctx, &s, nil))
			return s.ID
		}

		noneNone := makeScene("none-none", nil, nil)
		b20 := makeScene("b-20", &stB.ID, d20)
		aNone := makeScene("a-none", &stA.ID, nil)
		none21 := makeScene("none-21", nil, d21)
		a21 := makeScene("a-21", &stA.ID, d21)
		none20 := makeScene("none-20", nil, d20)
		a20 := makeScene("a-20", &stA.ID, d20)

		query := func(perPage, page int, sorts ...models.FindSort) []int {
			q := nullSortToken
			r, err := db.Scene().Query(ctx, models.SceneQueryOptions{QueryOptions: models.QueryOptions{
				FindFilter: &models.FindFilterType{Q: &q, PerPage: &perPage, Page: &page, Sorts: sorts},
			}})
			require.NoError(t, err)
			return r.IDs
		}

		for _, tt := range []struct {
			name  string
			sorts []models.FindSort
			want  []int
		}{
			{
				name:  "studio ASC, date ASC",
				sorts: []models.FindSort{{Sort: "studio", Direction: &asc}, {Sort: "date", Direction: &asc}},
				want:  []int{a20, a21, aNone, b20, none20, none21, noneNone},
			},
			{
				name:  "studio ASC, date DESC",
				sorts: []models.FindSort{{Sort: "studio", Direction: &asc}, {Sort: "date", Direction: &desc}},
				want:  []int{a21, a20, aNone, b20, none21, none20, noneNone},
			},
			{
				name:  "studio DESC, date ASC",
				sorts: []models.FindSort{{Sort: "studio", Direction: &desc}, {Sort: "date", Direction: &asc}},
				want:  []int{b20, a20, a21, aNone, none20, none21, noneNone},
			},
			{
				name:  "studio DESC, date DESC",
				sorts: []models.FindSort{{Sort: "studio", Direction: &desc}, {Sort: "date", Direction: &desc}},
				want:  []int{b20, a21, a20, aNone, none21, none20, noneNone},
			},
			{
				name:  "date ASC, studio ASC",
				sorts: []models.FindSort{{Sort: "date", Direction: &asc}, {Sort: "studio", Direction: &asc}},
				want:  []int{a20, b20, none20, a21, none21, aNone, noneNone},
			},
			{
				name:  "date DESC, studio DESC",
				sorts: []models.FindSort{{Sort: "date", Direction: &desc}, {Sort: "studio", Direction: &desc}},
				want:  []int{a21, none21, b20, a20, none20, aNone, noneNone},
			},
		} {
			assert.Equal(t, tt.want, query(models.PerPageAll, 1, tt.sorts...), tt.name)

			var paged []int
			for page := 1; page <= 4; page++ {
				paged = append(paged, query(2, page, tt.sorts...)...)
			}
			assert.Equal(t, tt.want, paged, tt.name+" paged")
		}
	})
}
