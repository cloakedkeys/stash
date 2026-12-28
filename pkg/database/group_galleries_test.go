//go:build integration

package database_test

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"github.com/stashapp/stash/pkg/gallery"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// galleries in groups (DF-8 part A), as audios are

func createGroupGalleriesGroup(ctx context.Context, t *testing.T, name string, containing ...int) int {
	t.Helper()
	g := &models.Group{Name: "group galleries " + name}
	require.NoError(t, db.Group().Create(ctx, g))
	if len(containing) > 0 {
		var parents []models.GroupIDDescription
		for _, id := range containing {
			parents = append(parents, models.GroupIDDescription{GroupID: id})
		}
		_, err := db.Group().UpdatePartial(ctx, g.ID, models.GroupPartial{
			ContainingGroups: &models.UpdateGroupDescriptions{Mode: models.RelationshipUpdateModeSet, Groups: parents},
		})
		require.NoError(t, err)
	}
	return g.ID
}

func createGroupGalleriesGallery(ctx context.Context, t *testing.T, title string, groups ...models.GroupsGalleries) int {
	t.Helper()
	g := models.NewGallery()
	g.Title = "group galleries " + title
	if groups != nil {
		g.Groups = models.NewRelatedGroupsGallery(groups)
	}
	require.NoError(t, db.Gallery().Create(ctx, &models.CreateGalleryInput{Gallery: &g}))
	return g.ID
}

func galleryGroupLinks(ctx context.Context, t *testing.T, id int) []models.GroupsGalleries {
	t.Helper()
	links, err := db.Gallery().GetGroups(ctx, id)
	require.NoError(t, err)
	return links
}

func galleryIDsOf(galleries []*models.Gallery) []int {
	var ret []int
	for _, g := range galleries {
		ret = append(ret, g.ID)
	}
	return ret
}

func TestGalleryGroupsAddRemoveReorder(t *testing.T) {
	runWithRollbackTxn(t, "links", func(t *testing.T, ctx context.Context) {
		a := createGroupGalleriesGroup(ctx, t, "a")
		b := createGroupGalleriesGroup(ctx, t, "b")
		c := createGroupGalleriesGroup(ctx, t, "c")

		id := createGroupGalleriesGallery(ctx, t, "one", models.GroupsGalleries{GroupID: a, GalleryIndex: intPtr(2)})
		assert.Equal(t, []models.GroupsGalleries{{GroupID: a, GalleryIndex: intPtr(2)}}, galleryGroupLinks(ctx, t, id))

		// a gallery without groups has an empty list, not nil
		none := createGroupGalleriesGallery(ctx, t, "none")
		assert.Equal(t, []models.GroupsGalleries{}, galleryGroupLinks(ctx, t, none))

		// add keeps the existing link and its number
		_, err := db.Gallery().UpdatePartial(ctx, id, models.GalleryPartial{GroupIDs: &models.UpdateGroupIDsGallery{
			Mode:   models.RelationshipUpdateModeAdd,
			Groups: []models.GroupsGalleries{{GroupID: a}, {GroupID: b, GalleryIndex: intPtr(1)}},
		}})
		require.NoError(t, err)
		assert.ElementsMatch(t, []models.GroupsGalleries{
			{GroupID: a, GalleryIndex: intPtr(2)},
			{GroupID: b, GalleryIndex: intPtr(1)},
		}, galleryGroupLinks(ctx, t, id))

		_, err = db.Gallery().UpdatePartial(ctx, id, models.GalleryPartial{GroupIDs: &models.UpdateGroupIDsGallery{
			Mode:   models.RelationshipUpdateModeRemove,
			Groups: []models.GroupsGalleries{{GroupID: a}},
		}})
		require.NoError(t, err)
		assert.Equal(t, []models.GroupsGalleries{{GroupID: b, GalleryIndex: intPtr(1)}}, galleryGroupLinks(ctx, t, id))

		// set replaces them, with new numbers
		_, err = db.Gallery().UpdatePartial(ctx, id, models.GalleryPartial{GroupIDs: &models.UpdateGroupIDsGallery{
			Mode:   models.RelationshipUpdateModeSet,
			Groups: []models.GroupsGalleries{{GroupID: b, GalleryIndex: intPtr(5)}, {GroupID: c}},
		}})
		require.NoError(t, err)
		assert.ElementsMatch(t, []models.GroupsGalleries{
			{GroupID: b, GalleryIndex: intPtr(5)},
			{GroupID: c},
		}, galleryGroupLinks(ctx, t, id))

		// a full update with the groups loaded replaces them; without, keeps them
		g, err := db.Gallery().Find(ctx, id)
		require.NoError(t, err)
		require.NoError(t, db.Gallery().Update(ctx, &models.UpdateGalleryInput{Gallery: g}))
		assert.Len(t, galleryGroupLinks(ctx, t, id), 2)
		g.Groups = models.NewRelatedGroupsGallery([]models.GroupsGalleries{{GroupID: a}})
		require.NoError(t, db.Gallery().Update(ctx, &models.UpdateGalleryInput{Gallery: g}))
		assert.Equal(t, []models.GroupsGalleries{{GroupID: a}}, galleryGroupLinks(ctx, t, id))

		got, err := db.Gallery().FindByGroupID(ctx, a)
		require.NoError(t, err)
		assert.Equal(t, []int{id}, galleryIDsOf(got))
	})
}

func TestGalleryGroupsRefusesBadLinks(t *testing.T) {
	runWithRollbackTxn(t, "twice", func(t *testing.T, ctx context.Context) {
		a := createGroupGalleriesGroup(ctx, t, "twice")
		g := models.NewGallery()
		g.Title = "group galleries twice"
		g.Groups = models.NewRelatedGroupsGallery([]models.GroupsGalleries{{GroupID: a}, {GroupID: a}})
		err := db.Gallery().Create(ctx, &models.CreateGalleryInput{Gallery: &g})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "listed more than once")
	})
	runWithRollbackTxn(t, "missing group", func(t *testing.T, ctx context.Context) {
		g := models.NewGallery()
		g.Title = "group galleries missing"
		g.Groups = models.NewRelatedGroupsGallery([]models.GroupsGalleries{{GroupID: 999999}})
		require.Error(t, db.Gallery().Create(ctx, &models.CreateGalleryInput{Gallery: &g}))
	})
}

func TestGalleryGroupsGoWithTheGroupOrGallery(t *testing.T) {
	runWithRollbackTxn(t, "cascade", func(t *testing.T, ctx context.Context) {
		a := createGroupGalleriesGroup(ctx, t, "doomed")
		b := createGroupGalleriesGroup(ctx, t, "kept")
		id := createGroupGalleriesGallery(ctx, t, "cascade", models.GroupsGalleries{GroupID: a}, models.GroupsGalleries{GroupID: b})
		other := createGroupGalleriesGallery(ctx, t, "doomed gallery", models.GroupsGalleries{GroupID: b})

		require.NoError(t, db.Group().Destroy(ctx, a))
		assert.Equal(t, []models.GroupsGalleries{{GroupID: b}}, galleryGroupLinks(ctx, t, id))

		require.NoError(t, db.Gallery().Destroy(ctx, other))
		got, err := db.Gallery().FindByGroupID(ctx, b)
		require.NoError(t, err)
		assert.Equal(t, []int{id}, galleryIDsOf(got))
	})
}

func TestGalleryGroupsFilterAndCount(t *testing.T) {
	runWithRollbackTxn(t, "filter", func(t *testing.T, ctx context.Context) {
		parent := createGroupGalleriesGroup(ctx, t, "parent")
		child := createGroupGalleriesGroup(ctx, t, "child", parent)
		empty := createGroupGalleriesGroup(ctx, t, "empty")

		inParent := createGroupGalleriesGallery(ctx, t, "in parent", models.GroupsGalleries{GroupID: parent, GalleryIndex: intPtr(2)})
		inBoth := createGroupGalleriesGallery(ctx, t, "in both",
			models.GroupsGalleries{GroupID: parent, GalleryIndex: intPtr(1)},
			models.GroupsGalleries{GroupID: child})
		inChild := createGroupGalleriesGallery(ctx, t, "in child", models.GroupsGalleries{GroupID: child})
		outside := createGroupGalleriesGallery(ctx, t, "outside")

		query := func(c *models.HierarchicalMultiCriterionInput, sort string) []int {
			t.Helper()
			f := &models.FindFilterType{PerPage: intPtr(models.PerPageAll)}
			if sort != "" {
				f.Sort = &sort
			}
			got, _, err := db.Gallery().Query(ctx, &models.GalleryFilterType{
				Groups: c,
				Title:  &models.StringCriterionInput{Value: "group galleries ", Modifier: models.CriterionModifierIncludes},
			}, f)
			require.NoError(t, err)
			return galleryIDsOf(got)
		}
		ids := func(v ...int) []string {
			var ret []string
			for _, i := range v {
				ret = append(ret, strconv.Itoa(i))
			}
			return ret
		}

		assert.ElementsMatch(t, []int{inParent, inBoth}, query(&models.HierarchicalMultiCriterionInput{
			Value: ids(parent), Modifier: models.CriterionModifierIncludes,
		}, ""))
		// with sub-groups
		assert.ElementsMatch(t, []int{inParent, inBoth, inChild}, query(&models.HierarchicalMultiCriterionInput{
			Value: ids(parent), Modifier: models.CriterionModifierIncludes, Depth: intPtr(-1),
		}, ""))
		assert.ElementsMatch(t, []int{inChild, outside}, query(&models.HierarchicalMultiCriterionInput{
			Value: ids(parent), Modifier: models.CriterionModifierExcludes,
		}, ""))
		assert.ElementsMatch(t, []int{outside}, query(&models.HierarchicalMultiCriterionInput{
			Modifier: models.CriterionModifierIsNull,
		}, ""))
		// the group's own order
		assert.Equal(t, []int{inBoth, inParent}, query(&models.HierarchicalMultiCriterionInput{
			Value: ids(parent), Modifier: models.CriterionModifierIncludes,
		}, "group_gallery_number"))

		count := func(id int, depth *int) int {
			t.Helper()
			n, err := gallery.CountByGroupID(ctx, db.Gallery(), id, depth)
			require.NoError(t, err)
			return n
		}
		assert.Equal(t, 2, count(parent, nil))
		assert.Equal(t, 3, count(parent, intPtr(-1)))
		assert.Equal(t, 2, count(child, nil))
		assert.Equal(t, 0, count(empty, nil))

		groups := func(c *models.IntCriterionInput, sort string) []int {
			t.Helper()
			f := &models.FindFilterType{PerPage: intPtr(models.PerPageAll)}
			if sort != "" {
				f.Sort = &sort
			}
			got, _, err := db.Group().Query(ctx, &models.GroupFilterType{
				GalleryCount: c,
				Name:         &models.StringCriterionInput{Value: "group galleries ", Modifier: models.CriterionModifierIncludes},
			}, f)
			require.NoError(t, err)
			var ret []int
			for _, g := range got {
				ret = append(ret, g.ID)
			}
			return ret
		}
		assert.ElementsMatch(t, []int{parent, child}, groups(&models.IntCriterionInput{Value: 2, Modifier: models.CriterionModifierEquals}, ""))
		without := groups(&models.IntCriterionInput{Value: 0, Modifier: models.CriterionModifierEquals}, "")
		assert.Contains(t, without, empty)
		assert.NotContains(t, without, parent)
		assert.NotContains(t, without, child)
		sorted := groups(nil, "galleries_count")
		assert.Less(t, slices.Index(sorted, empty), slices.Index(sorted, parent), "fewest galleries first")
	})
}

func TestGalleryGroupsShowGroupsUnderALibraryLimit(t *testing.T) {
	runWithRollbackTxn(t, "limit", func(t *testing.T, ctx context.Context) {
		tag := &models.Tag{Name: "group galleries allowed"}
		require.NoError(t, db.Tag().Create(ctx, &models.CreateTagInput{Tag: tag}))
		seen := createGroupGalleriesGroup(ctx, t, "seen")
		hidden := createGroupGalleriesGroup(ctx, t, "hidden")

		g := models.NewGallery()
		g.Title = "group galleries limited"
		g.TagIDs = models.NewRelatedIDs([]int{tag.ID})
		g.Groups = models.NewRelatedGroupsGallery([]models.GroupsGalleries{{GroupID: seen}})
		require.NoError(t, db.Gallery().Create(ctx, &models.CreateGalleryInput{Gallery: &g}))
		createGroupGalleriesGallery(ctx, t, "not allowed", models.GroupsGalleries{GroupID: hidden})

		limited := models.WithLibraryLimit(ctx, &models.LibraryLimit{TagIDs: []int{tag.ID}})
		got, err := db.Group().Find(limited, seen)
		require.NoError(t, err)
		assert.NotNil(t, got, "a group with a gallery that may be seen")
		got, err = db.Group().Find(limited, hidden)
		require.NoError(t, err)
		assert.Nil(t, got)
	})
}
