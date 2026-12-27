package generate

import (
	"context"
	"strconv"

	"github.com/stashapp/stash/pkg/ffmpeg"
	"github.com/stashapp/stash/pkg/ffmpeg/transcoder"
	"github.com/stashapp/stash/pkg/fsutil"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
)

const (
	markerPreviewWidth        = 640
	markerPreviewAudioBitrate = "64k"

	markerImageDuration = 5
	markerWebpFPS       = 12

	markerPreviewCRF        = 24
	markerScreenshotQuality = 2
)

// markerPreviewDuration resolves how long a marker preview video should be.
// It honors an explicit, positive marker interval (endSeconds - seconds),
// capped by maxDuration when that is positive (maxDuration <= 0 disables the
// ceiling). Markers without a usable interval (nil end, or end <= start) fall
// back to defaultDuration. The boolean return is false when the resolved
// duration is non-positive — e.g. a misconfigured default — signalling that
// generation should be skipped rather than emitting a malformed ffmpeg call.
func markerPreviewDuration(seconds float64, endSeconds *float64, maxDuration int, defaultDuration int) (float64, bool) {
	duration := float64(defaultDuration)

	// The marker form permits end == start, so a non-positive interval is valid
	// user data, not an error: fall back to the default duration and warn.
	if endSeconds != nil {
		interval := *endSeconds - seconds
		switch {
		case interval <= 0:
			logger.Warnf("[generator] marker at %.2fs has non-positive interval (end=%.2f); using default duration", seconds, *endSeconds)
		case maxDuration <= 0 || interval <= float64(maxDuration):
			duration = interval
		default:
			duration = float64(maxDuration)
		}
	}

	return duration, duration > 0
}

// MarkerPreviewVideoOptions holds the settings for generating a marker preview video.
type MarkerPreviewVideoOptions struct {
	IncludeAudio    bool
	MaxDuration     int
	DefaultDuration int
	Codec           models.GeneratedVideoCodec
}

func (g Generator) MarkerPreviewVideo(ctx context.Context, path string, width, height int, hash string, seconds float64, endSeconds *float64, options MarkerPreviewVideoOptions, codec ffmpeg.VideoCodec, fullhw bool) error {
	lockCtx := g.LockManager.ReadLock(ctx, path)
	defer lockCtx.Cancel()

	output := g.MarkerPaths.GetVideoPreviewPath(hash, int(seconds))
	if !g.Overwrite {
		if exists, _ := fsutil.FileExists(output); exists {
			return nil
		}
	}

	duration, generate := markerPreviewDuration(seconds, endSeconds, options.MaxDuration, options.DefaultDuration)
	if !generate {
		logger.Warnf("[generator] marker at %.2fs resolved to a non-positive preview duration (%.2fs); skipping video preview generation — check the Default marker preview duration setting", seconds, duration)
		return nil
	}

	if err := g.generateFile(lockCtx, g.MarkerPaths, mp4Pattern, output, g.markerPreviewVideo(path, width, height, codec, fullhw, sceneMarkerOptions{
		Seconds:  seconds,
		Duration: duration,
		Audio:    options.IncludeAudio,
		Codec:    options.Codec,
	})); err != nil {
		return err
	}

	logger.Debug("created marker video: ", output)

	return nil
}

// markerPreviewPreset returns the fixed (not user-configurable) preset for marker previews.
// x265 veryslow is ~10x slower than x264 veryslow (33s vs 3s per 20s clip), and SVT-AV1's
// veryslow mapping (preset 4) is similarly slow, so only H.264 keeps veryslow.
func markerPreviewPreset(codec models.GeneratedVideoCodec) string {
	if codec == models.GeneratedVideoCodecHevc || codec == models.GeneratedVideoCodecAv1 {
		return "slow"
	}
	return "veryslow"
}

type sceneMarkerOptions struct {
	Seconds  float64
	Duration float64
	Audio    bool
	Codec    models.GeneratedVideoCodec
}

func (g Generator) markerPreviewVideo(path string, width, height int, codec ffmpeg.VideoCodec, fullhw bool, options sceneMarkerOptions) generateFn {
	return func(lockCtx *fsutil.LockContext, tmpFn string) error {
		if g.Range.IsPart() {
			options.Seconds, options.Duration = g.rangeSegment(options.Seconds, options.Duration)
		}
		videoFilter, fullhw := g.previewVideoFilter(codec, width, height, markerPreviewWidth, fullhw)

		videoArgs := videoEncoderArgs(codec, markerPreviewPreset(options.Codec), markerPreviewCRF, g.FFMpegConfig.GetGenerationThreads())
		videoArgs = videoArgs.VideoFilter(videoFilter)
		videoArgs = append(videoArgs,
			"-movflags", "+faststart",
			"-strict", "-2",
		)
		videoArgs = videoArgs.MovieTimescale(g.Encoder.Version())

		extraInputArgs := g.Encoder.HWDeviceInit(ffmpeg.Args{}, codec, fullhw)

		trimOptions := transcoder.TranscodeOptions{
			Duration:       options.Duration,
			StartTime:      options.Seconds,
			OutputPath:     tmpFn,
			VideoCodec:     codec,
			VideoArgs:      videoArgs,
			ExtraInputArgs: extraInputArgs,
		}

		if options.Audio {
			var audioArgs ffmpeg.Args
			audioArgs = audioArgs.AudioBitrate(markerPreviewAudioBitrate)

			trimOptions.AudioCodec = ffmpeg.AudioCodecAAC
			trimOptions.AudioArgs = audioArgs
		}

		args := transcoder.Transcode(path, trimOptions)

		return g.generate(lockCtx, args)
	}
}

func (g Generator) SceneMarkerWebp(ctx context.Context, path string, hash string, seconds float64) error {
	lockCtx := g.LockManager.ReadLock(ctx, path)
	defer lockCtx.Cancel()

	output := g.MarkerPaths.GetWebpPreviewPath(hash, int(seconds))
	if !g.Overwrite {
		if exists, _ := fsutil.FileExists(output); exists {
			return nil
		}
	}

	if err := g.generateFile(lockCtx, g.MarkerPaths, webpPattern, output, g.sceneMarkerWebp(path, sceneMarkerOptions{
		Seconds: seconds,
	})); err != nil {
		return err
	}

	logger.Debug("created marker image: ", output)

	return nil
}

func (g Generator) sceneMarkerWebp(path string, options sceneMarkerOptions) generateFn {
	return func(lockCtx *fsutil.LockContext, tmpFn string) error {
		videoFilter := g.FlatVR
		if videoFilter == "" {
			videoFilter = videoFilter.SquarePixels(g.SampleAspectRatio)
		}
		videoFilter = videoFilter.ScaleWidth(markerPreviewWidth)
		videoFilter = videoFilter.Fps(markerWebpFPS)

		var videoArgs ffmpeg.Args
		videoArgs = videoArgs.VideoFilter(videoFilter)
		videoArgs = append(videoArgs,
			"-lossless", "1",
			"-q:v", "70",
			"-compression_level", "6",
			"-preset", "default",
			"-loop", "0",
			"-threads", strconv.Itoa(g.FFMpegConfig.GetGenerationThreads()),
		)

		duration := float64(markerImageDuration)
		if g.Range.IsPart() {
			options.Seconds, duration = g.rangeSegment(options.Seconds, duration)
		}
		trimOptions := transcoder.TranscodeOptions{
			Duration:   duration,
			StartTime:  float64(options.Seconds),
			OutputPath: tmpFn,
			VideoCodec: ffmpeg.VideoCodecLibWebP,
			VideoArgs:  videoArgs,
		}

		args := transcoder.Transcode(path, trimOptions)

		return g.generate(lockCtx, args)
	}
}

func (g Generator) SceneMarkerScreenshot(ctx context.Context, path string, hash string, seconds float64, width int) error {
	lockCtx := g.LockManager.ReadLock(ctx, path)
	defer lockCtx.Cancel()

	output := g.MarkerPaths.GetScreenshotPath(hash, int(seconds))
	if !g.Overwrite {
		if exists, _ := fsutil.FileExists(output); exists {
			return nil
		}
	}

	if err := g.generateFile(lockCtx, g.MarkerPaths, jpgPattern, output, g.sceneMarkerScreenshot(path, SceneMarkerScreenshotOptions{
		Seconds: seconds,
		Width:   width,
	})); err != nil {
		return err
	}

	logger.Debug("created marker screenshot: ", output)

	return nil
}

type SceneMarkerScreenshotOptions struct {
	Seconds float64
	Width   int
}

func (g Generator) sceneMarkerScreenshot(input string, options SceneMarkerScreenshotOptions) generateFn {
	return func(lockCtx *fsutil.LockContext, tmpFn string) error {
		ssOptions := transcoder.ScreenshotOptions{
			SampleAspectRatio: g.SampleAspectRatio,
			Filter:            g.FlatVR,
			OutputPath:        tmpFn,
			OutputType:        transcoder.ScreenshotOutputTypeImage2,
			Quality:           markerScreenshotQuality,
			Width:             options.Width,
		}

		if g.FlatVR != "" {
			// smaller than the video, and shouldn't be enlarged
			ssOptions.Width = 0
		}

		if g.Range.IsPart() {
			options.Seconds, ssOptions.Duration = g.rangeSegment(options.Seconds, 1)
			ssOptions.SlowSeek = true
		}
		args := transcoder.ScreenshotTime(input, options.Seconds, ssOptions)

		return g.generate(lockCtx, args)
	}
}
