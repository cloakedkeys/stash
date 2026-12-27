package api

import (
	"context"
	"fmt"
	"strconv"

	"github.com/stashapp/stash/internal/api/urlbuilders"
	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/pkg/ffmpeg"
	"github.com/stashapp/stash/pkg/models"
	scenePkg "github.com/stashapp/stash/pkg/scene"
	"github.com/stashapp/stash/pkg/signedurl"
)

func (r *queryResolver) SceneStreams(ctx context.Context, id *string, fileID *string) ([]*manager.SceneStreamEndpoint, error) {
	sceneID, err := strconv.Atoi(*id)
	if err != nil {
		return nil, err
	}

	// find the scene
	var scene *models.Scene
	if err := r.withReadTxn(ctx, func(ctx context.Context) error {
		var err error
		scene, err = r.repository.Scene.Find(ctx, sceneID)

		if err != nil || scene == nil {
			return err
		}

		if fileID != nil {
			return scene.LoadFiles(ctx, r.repository.Scene)
		}
		return scene.LoadPrimaryFile(ctx, r.repository.File)
	}); err != nil {
		return nil, err
	}

	if scene == nil {
		return nil, fmt.Errorf("scene with id %d not found", sceneID)
	}

	if fileID != nil {
		fileIDInt, err := strconv.Atoi(*fileID)
		if err != nil {
			return nil, fmt.Errorf("converting file id: %w", err)
		}
		if scene = scenePkg.WithFile(scene, models.FileID(fileIDInt)); scene == nil {
			return nil, fmt.Errorf("file with id %d is not a file of scene %d", fileIDInt, sceneID)
		}
	}

	config := manager.GetInstance().Config

	baseURL, _ := ctx.Value(BaseURLCtxKey).(string)
	builder := urlbuilders.NewSceneURLBuilder(baseURL, scene)

	streamURL := builder.GetStreamURL()
	signURL(ctx, config, streamURL, signedurl.DerivePrefix(streamURL.Path))
	if fileID != nil {
		query := streamURL.Query()
		query.Set(ffmpeg.FileIDParam, *fileID)
		streamURL.RawQuery = query.Encode()
	}

	return manager.GetSceneStreamPaths(scene, streamURL, config.GetMaxStreamingTranscodeSize())
}
