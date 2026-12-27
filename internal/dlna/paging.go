package dlna

import (
	"context"
	"fmt"
	"math"
	"strconv"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/scene"
)

type scenePager struct {
	query    sceneQuery
	parentID string
}

func (p *scenePager) getPageID(page int) string {
	return p.parentID + "/page/" + strconv.Itoa(page)
}

func (p *scenePager) getPages(ctx context.Context, r models.SceneQueryer, total int) ([]interface{}, error) {
	var objs []interface{}

	// get the first scene of each page to set an appropriate title
	pages := int(math.Ceil(float64(total) / float64(pageSize)))

	for page := 1; page <= pages; page++ {
		// TODO - this is really slow. Not sure if there's a better way
		title := fmt.Sprintf("Page %d", page)
		// the first letters only help if the scenes are sorted by them
		if p.query.sort == "title" && (pages <= 10 || (page-1)%(pages/10) == 0) {
			thisPage := ((page - 1) * pageSize) + 1
			scenes, err := scene.Query(ctx, r, p.query.filter, p.query.findFilter(thisPage, 1))
			if err != nil {
				return nil, err
			}

			if len(scenes) == 0 {
				// removed since they were counted
				break
			}

			sceneTitle := scenes[0].GetTitle()

			// use the first three letters as a prefix
			if letters := []rune(sceneTitle); len(letters) > 3 {
				sceneTitle = string(letters[:3])
			}

			title += fmt.Sprintf(" (%s...)", sceneTitle)
		}

		objs = append(objs, makeStorageFolder(p.getPageID(page), title, p.parentID))
	}

	return objs, nil
}

func (p *scenePager) getPageVideos(ctx context.Context, r SceneFinder, f models.FileGetter, page int, host string) ([]interface{}, error) {
	var objs []interface{}

	scenes, err := scene.Query(ctx, r, p.query.filter, p.query.findFilter(page, pageSize))
	if err != nil {
		return nil, err
	}

	for _, s := range scenes {
		if err := s.LoadPrimaryFile(ctx, f); err != nil {
			return nil, err
		}

		objs = append(objs, sceneToContainer(s, p.parentID, host))
	}

	return objs, nil
}
