package manager

import (
	"context"
	"fmt"
	"time"

	"github.com/stashapp/stash/pkg/ffmpeg"
	"github.com/stashapp/stash/pkg/fsutil"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	scenePkg "github.com/stashapp/stash/pkg/scene"
	"github.com/stashapp/stash/pkg/scene/generate"
)

const markerPreviewTargetWidth = 640

type GenerateMarkersTask struct {
	repository          models.Repository
	Scene               *models.Scene
	Marker              *models.SceneMarker
	Overwrite           bool
	fileNamingAlgorithm models.HashAlgorithm

	VideoPreview bool
	ImagePreview bool
	Screenshot   bool
	Codec        models.GeneratedVideoCodec

	generator *generate.Generator
}

func (t *GenerateMarkersTask) GetDescription() string {
	if t.Scene != nil {
		return fmt.Sprintf("Generating markers for %s", t.Scene.Path)
	} else if t.Marker != nil {
		return fmt.Sprintf("Generating marker preview for marker ID %d", t.Marker.ID)
	}

	return "Generating markers"
}

func (t *GenerateMarkersTask) Start(ctx context.Context) {
	generator := *t.generator
	t.generator = &generator

	if t.Scene != nil {
		t.generateSceneMarkers(ctx, t.Scene)
	}

	if t.Marker != nil {
		t.generateSpecificMarker(ctx, t.Marker)
	}
}

func (t *GenerateMarkersTask) generateSpecificMarker(ctx context.Context, marker *models.SceneMarker) {
	var scene *models.Scene
	r := t.repository
	if err := r.WithReadTxn(ctx, func(ctx context.Context) error {
		var err error
		scene, err = r.Scene.Find(ctx, marker.SceneID)
		if err != nil {
			return err
		}
		if scene == nil {
			return fmt.Errorf("scene with id %d not found", marker.SceneID)
		}

		return scene.LoadPrimaryFile(ctx, r.File)
	}); err != nil {
		logger.Errorf("error finding scene for marker generation: %v", err)
		return
	}

	videoFile := scene.Files.Primary()

	if videoFile == nil || videoFile.Width == 0 || videoFile.Height == 0 {
		// nothing to do
		return
	}

	if err := t.setMarkerSampleAspectRatio(videoFile.Path); err != nil {
		logger.Errorf("error reading marker video file: %v", err)
		return
	}

	codec, fullhw := t.determineMarkerCodec(ctx, videoFile)

	if err := t.generateMarker(videoFile, scene, marker, codec, fullhw); err != nil {
		logger.Errorf("[generator] error generating marker files for scene (%d) marker (%d) at %s: %v", scene.ID, marker.ID, formatSeconds(float64(marker.Seconds)), err)
	}
}

func (t *GenerateMarkersTask) setMarkerSampleAspectRatio(path string) error {
	videoFile, err := instance.FFProbe.NewVideoFile(path)
	if err != nil {
		return err
	}
	t.generator.SampleAspectRatio = videoFile.SampleAspectRatio()
	return nil
}

func (t *GenerateMarkersTask) determineMarkerCodec(ctx context.Context, videoFile *models.VideoFile) (ffmpeg.VideoCodec, bool) {
	if !t.VideoPreview {
		return ffmpeg.VideoCodecLibX264, false
	}
	targetHeight := ffmpeg.ScaledShortSide(videoFile.Width, videoFile.Height, markerPreviewTargetWidth)
	return t.generator.DetermineGeneratedCodec(ctx, t.Codec, videoFile.Path, videoFile.Width, videoFile.Height, targetHeight)
}

func formatSeconds(seconds float64) string {
	d := time.Duration(float64(time.Second) * seconds)
	return d.String()
}

func (t *GenerateMarkersTask) generateSceneMarkers(ctx context.Context, scene *models.Scene) {
	var sceneMarkers []*models.SceneMarker
	r := t.repository
	if err := r.WithReadTxn(ctx, func(ctx context.Context) error {
		var err error
		sceneMarkers, err = r.SceneMarker.FindBySceneID(ctx, scene.ID)
		return err
	}); err != nil {
		logger.Errorf("error getting scene markers: %s", err.Error())
		return
	}

	videoFile := scene.Files.Primary()

	if len(sceneMarkers) == 0 || videoFile == nil || videoFile.Width == 0 || videoFile.Height == 0 {
		return
	}

	if err := t.setMarkerSampleAspectRatio(videoFile.Path); err != nil {
		logger.Errorf("error reading marker video file: %v", err)
		return
	}

	codec, fullhw := t.determineMarkerCodec(ctx, videoFile)
	sceneHash := scenePkg.GeneratedKey(scene, t.fileNamingAlgorithm)

	for i, sceneMarker := range sceneMarkers {
		index := i + 1
		logger.Progressf("[generator] <%s> scene marker %d of %d", sceneHash, index, len(sceneMarkers))

		if err := t.generateMarker(videoFile, scene, sceneMarker, codec, fullhw); err != nil {
			logger.Errorf("[generator] error generating marker files for scene (%d) marker (%d) at %s: %v", scene.ID, sceneMarker.ID, formatSeconds(float64(sceneMarker.Seconds)), err)
		}
	}
}

func (t *GenerateMarkersTask) generateMarker(videoFile *models.VideoFile, scene *models.Scene, sceneMarker *models.SceneMarker, codec ffmpeg.VideoCodec, fullhw bool) error {
	sceneHash := scenePkg.GeneratedKey(scene, t.fileNamingAlgorithm)
	seconds := float64(sceneMarker.Seconds)

	if scenePkg.HasRange(scene) && (seconds < 0 || seconds >= (ffmpeg.StreamRange{Start: scene.StartTime, End: scene.EndTime}).Duration(videoFile.Duration)) {
		return fmt.Errorf("scene marker is outside the part range")
	}

	// check if marker past duration
	if seconds > float64(videoFile.Duration) {
		return fmt.Errorf("scene marker at %s exceeds scene's video duration of %s", formatSeconds(seconds), formatSeconds(videoFile.Duration))
	}

	generator := *t.generator
	g := &generator
	g.Range = ffmpeg.StreamRange{Start: scene.StartTime, End: scene.EndTime}
	g.FlatVR = flatVRFilter(videoFile)
	if scenePkg.HasRange(scene) && g.Range.End == nil {
		end := videoFile.Duration
		g.Range.End = &end
	}

	if t.VideoPreview {
		if err := g.MarkerPreviewVideo(context.TODO(), videoFile.Path, videoFile.Width, videoFile.Height, sceneHash, seconds, sceneMarker.EndSeconds, generate.MarkerPreviewVideoOptions{
			IncludeAudio:    instance.Config.GetPreviewAudio(),
			MaxDuration:     instance.Config.GetMaxMarkerPreviewDuration(),
			DefaultDuration: instance.Config.GetDefaultMarkerPreviewDuration(),
			Codec:           t.Codec,
		}, codec, fullhw); err != nil {
			logger.Errorf("[generator] failed to generate marker video for scene (%d) marker (%d) at %s: %v", scene.ID, sceneMarker.ID, formatSeconds(float64(sceneMarker.Seconds)), err)
			logErrorOutput(err)
		}
	}

	if t.ImagePreview {
		if err := g.SceneMarkerWebp(context.TODO(), videoFile.Path, sceneHash, seconds); err != nil {
			logger.Errorf("[generator] failed to generate marker image for scene (%d) marker (%d) at %s: %v", scene.ID, sceneMarker.ID, formatSeconds(float64(sceneMarker.Seconds)), err)
			logErrorOutput(err)
		}
	}

	if t.Screenshot {
		if err := g.SceneMarkerScreenshot(context.TODO(), videoFile.Path, sceneHash, seconds, videoFile.Width); err != nil {
			logger.Errorf("[generator] failed to generate marker screenshot for scene (%d) marker (%d) at %s: %v", scene.ID, sceneMarker.ID, formatSeconds(float64(sceneMarker.Seconds)), err)
			logErrorOutput(err)
		}
	}

	return nil
}

func (t *GenerateMarkersTask) markersNeeded(ctx context.Context) int {
	markers := 0
	sceneMarkers, err := t.repository.SceneMarker.FindBySceneID(ctx, t.Scene.ID)
	if err != nil {
		logger.Errorf("error finding scene markers: %s", err.Error())
		return 0
	}

	if len(sceneMarkers) == 0 || t.Scene.Files.Primary() == nil {
		return 0
	}

	sceneHash := scenePkg.GeneratedKey(t.Scene, t.fileNamingAlgorithm)
	for _, sceneMarker := range sceneMarkers {
		seconds := int(sceneMarker.Seconds)

		if t.Overwrite || !t.markerExists(sceneHash, seconds) {
			markers++
		}
	}

	return markers
}

func (t *GenerateMarkersTask) markerExists(sceneChecksum string, seconds int) bool {
	if sceneChecksum == "" {
		return false
	}

	videoExists := !t.VideoPreview || t.videoExists(sceneChecksum, seconds)
	imageExists := !t.ImagePreview || t.imageExists(sceneChecksum, seconds)
	screenshotExists := !t.Screenshot || t.screenshotExists(sceneChecksum, seconds)

	return videoExists && imageExists && screenshotExists
}

func (t *GenerateMarkersTask) videoExists(sceneChecksum string, seconds int) bool {
	if sceneChecksum == "" {
		return false
	}

	videoPath := instance.Paths.SceneMarkers.GetVideoPreviewPath(sceneChecksum, seconds)
	videoExists, _ := fsutil.FileExists(videoPath)

	return videoExists
}

func (t *GenerateMarkersTask) imageExists(sceneChecksum string, seconds int) bool {
	if sceneChecksum == "" {
		return false
	}

	imagePath := instance.Paths.SceneMarkers.GetWebpPreviewPath(sceneChecksum, seconds)
	imageExists, _ := fsutil.FileExists(imagePath)

	return imageExists
}

func (t *GenerateMarkersTask) screenshotExists(sceneChecksum string, seconds int) bool {
	if sceneChecksum == "" {
		return false
	}

	screenshotPath := instance.Paths.SceneMarkers.GetScreenshotPath(sceneChecksum, seconds)
	screenshotExists, _ := fsutil.FileExists(screenshotPath)

	return screenshotExists
}
