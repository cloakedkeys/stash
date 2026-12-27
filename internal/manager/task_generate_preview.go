package manager

import (
	"context"
	"fmt"

	"github.com/stashapp/stash/pkg/ffmpeg"
	"github.com/stashapp/stash/pkg/fsutil"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/scene"
	"github.com/stashapp/stash/pkg/scene/generate"
)

type GeneratePreviewTask struct {
	Scene        models.Scene
	VideoPreview bool
	ImagePreview bool

	Options generate.PreviewOptions

	Overwrite           bool
	fileNamingAlgorithm models.HashAlgorithm

	generator *generate.Generator

	videoPreviewExists *bool
	imagePreviewExists *bool
}

func (t *GeneratePreviewTask) GetDescription() string {
	return fmt.Sprintf("Generating preview for %s", t.Scene.Path)
}

func (t *GeneratePreviewTask) Start(ctx context.Context) {
	generator := *t.generator
	t.generator = &generator

	videoChecksum := scene.GeneratedKey(&t.Scene, t.fileNamingAlgorithm)

	if t.videoPreviewRequired() {
		ffprobe := instance.FFProbe
		videoFile, err := ffprobe.NewVideoFile(t.Scene.Path)
		if err != nil {
			logger.Errorf("error reading video file: %v", err)
			return
		}

		t.generator.SampleAspectRatio = videoFile.SampleAspectRatio()
		t.generator.Range = ffmpeg.StreamRange{Start: t.Scene.StartTime, End: t.Scene.EndTime}
		if t.Scene.Files.PrimaryLoaded() {
			t.generator.FlatVR = flatVRFilter(t.Scene.Files.Primary())
		}

		if err := t.generateVideo(videoChecksum, videoFile.Path, videoFile.Width, videoFile.Height, videoFile.VideoStreamDuration, videoFile.FrameRate); err != nil {
			logger.Errorf("error generating preview: %v", err)
			logErrorOutput(err)
			return
		}
	}

	if t.imagePreviewRequired() {
		if err := t.generateWebp(videoChecksum); err != nil {
			logger.Errorf("error generating preview webp: %v", err)
			logErrorOutput(err)
		}
	}
}

func (t *GeneratePreviewTask) generateVideo(videoChecksum string, path string, width, height int, duration float64, frameRate float64) error {
	useVsync2 := false

	if frameRate <= 0.01 {
		logger.Errorf("[generator] Video framerate very low/high (%f) most likely vfr so using -vsync 2", frameRate)
		useVsync2 = true
	}

	if err := t.generator.PreviewVideo(context.TODO(), path, width, height, duration, videoChecksum, t.Options, false, useVsync2); err != nil {
		logger.Warnf("[generator] failed generating scene preview, trying fallback")
		if err := t.generator.PreviewVideo(context.TODO(), path, width, height, duration, videoChecksum, t.Options, true, useVsync2); err != nil {
			return err
		}
	}

	return nil
}

func (t *GeneratePreviewTask) generateWebp(videoChecksum string) error {
	previewPath := instance.Paths.Scene.GetVideoPreviewPath(videoChecksum)
	preview, err := instance.FFProbe.NewVideoFile(previewPath)
	if err != nil {
		return err
	}
	t.generator.SampleAspectRatio = preview.SampleAspectRatio()
	videoFilename := t.Scene.Path
	return t.generator.PreviewWebp(context.TODO(), videoFilename, videoChecksum)
}

func (t *GeneratePreviewTask) required() bool {
	return t.videoPreviewRequired() || t.imagePreviewRequired()
}

func (t *GeneratePreviewTask) videoPreviewRequired() bool {
	if !t.VideoPreview {
		return false
	}

	if t.Scene.Path == "" {
		return false
	}

	if t.Overwrite {
		return true
	}

	if scene.GeneratedKey(&t.Scene, t.fileNamingAlgorithm) == "" {
		return false
	}

	return !t.videoPreviewOnDisk()
}

func (t *GeneratePreviewTask) videoPreviewOnDisk() bool {
	if t.videoPreviewExists == nil {
		videoExists, _ := fsutil.FileExists(instance.Paths.Scene.GetVideoPreviewPath(scene.GeneratedKey(&t.Scene, t.fileNamingAlgorithm)))
		t.videoPreviewExists = &videoExists
	}

	return *t.videoPreviewExists
}

func (t *GeneratePreviewTask) imagePreviewRequired() bool {
	if !t.ImagePreview {
		return false
	}

	if t.Scene.Path == "" {
		return false
	}

	// the webp is cut from the video preview, so one must exist or be generated in this task
	if !t.VideoPreview && (scene.GeneratedKey(&t.Scene, t.fileNamingAlgorithm) == "" || !t.videoPreviewOnDisk()) {
		return false
	}

	if t.Overwrite {
		return true
	}

	sceneChecksum := scene.GeneratedKey(&t.Scene, t.fileNamingAlgorithm)
	if sceneChecksum == "" {
		return false
	}

	if t.imagePreviewExists == nil {
		imageExists, _ := fsutil.FileExists(instance.Paths.Scene.GetWebpPreviewPath(sceneChecksum))
		t.imagePreviewExists = &imageExists
	}

	return !*t.imagePreviewExists
}
