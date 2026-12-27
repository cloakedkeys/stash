package generate

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	_ "golang.org/x/image/bmp"

	"github.com/stashapp/stash/pkg/ffmpeg"
	"github.com/stashapp/stash/pkg/ffmpeg/transcoder"
	"github.com/stashapp/stash/pkg/fsutil"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/utils"
)

func (g Generator) SpriteScreenshot(ctx context.Context, input string, seconds float64, size int, isPortrait bool) (image.Image, error) {
	lockCtx := g.LockManager.ReadLock(ctx, input)
	defer lockCtx.Cancel()

	ssOptions := transcoder.ScreenshotOptions{
		SampleAspectRatio: g.SampleAspectRatio,
		OutputPath:        "-",
		OutputType:        transcoder.ScreenshotOutputTypeBMP,
	}

	if !isPortrait {
		ssOptions.Width = size
	} else {
		ssOptions.Height = size
	}

	if g.Range.IsPart() {
		seconds, ssOptions.Duration = g.rangeSegment(seconds, 1)
		ssOptions.SlowSeek = true
	}
	args := transcoder.ScreenshotTime(input, seconds, ssOptions)
	img, err := g.generateImage(lockCtx, args)
	if err != nil {
		logger.Warnf("[generator] fast sprite screenshot seek failed for %s at %.3fs, retrying with accurate seek: %v", input, seconds, err)

		ssOptions.SlowSeek = true
		if g.Range.IsPart() {
			// A short part can have more tiles than frames. If no frame exists
			// between this sample and the end, reuse the first frame in the
			// part rather than seeking beyond it.
			seconds, ssOptions.Duration = g.rangeSegment(0, g.Range.Duration(0))
		}
		args = transcoder.ScreenshotTime(input, seconds, ssOptions)
		return g.generateImage(lockCtx, args)
	}

	return img, nil
}

func (g Generator) SpriteScreenshotSlow(ctx context.Context, input string, frame int, size int, isPortrait bool) (image.Image, error) {
	lockCtx := g.LockManager.ReadLock(ctx, input)
	defer lockCtx.Cancel()

	ssOptions := transcoder.ScreenshotOptions{
		SampleAspectRatio: g.SampleAspectRatio,
		OutputPath:        "-",
		OutputType:        transcoder.ScreenshotOutputTypeBMP,
		FFMpegVersion:     g.Encoder.Version(),
	}

	if !isPortrait {
		ssOptions.Width = size
	} else {
		ssOptions.Height = size
	}

	args := transcoder.ScreenshotFrame(input, frame, ssOptions)

	return g.generateImage(lockCtx, args)
}

func (g Generator) generateImage(lockCtx *fsutil.LockContext, args ffmpeg.Args) (image.Image, error) {
	out, err := g.generateOutput(lockCtx, args)
	if err != nil {
		return nil, err
	}

	img, _, err := image.Decode(bytes.NewReader(out))
	if err != nil {
		return nil, fmt.Errorf("decoding image from ffmpeg: %w", err)
	}

	return img, nil
}

func (g Generator) CombineSpriteImages(images []image.Image) image.Image {
	// Combine all of the thumbnails into a sprite image
	width := images[0].Bounds().Size().X
	height := images[0].Bounds().Size().Y
	gridSize := GetSpriteGridSize(len(images))
	canvasWidth := width * gridSize
	canvasHeight := height * gridSize
	montage := image.NewNRGBA(image.Rect(0, 0, canvasWidth, canvasHeight))
	for index := 0; index < len(images); index++ {
		x := width * (index % gridSize)
		y := height * int(math.Floor(float64(index)/float64(gridSize)))
		img := images[index]
		dstRect := img.Bounds().Sub(img.Bounds().Min).Add(image.Pt(x, y))
		draw.Draw(montage, dstRect, img, img.Bounds().Min, draw.Src)
	}

	return montage
}

// GetSpriteGridSize return the required size of a grid, where the number of images in width
// equals the number of images in height, to hold 'imageCount' images
func GetSpriteGridSize(imageCount int) int {
	return int(math.Ceil(math.Sqrt(float64(imageCount))))
}

func (g Generator) SpriteVTT(ctx context.Context, output string, spritePath string, stepSize float64, spriteChunks int) error {
	lockCtx := g.LockManager.ReadLock(ctx, spritePath)
	defer lockCtx.Cancel()
	return g.generateFile(lockCtx, g.ScenePaths, vttPattern, output, g.spriteVTT(spritePath, stepSize, spriteChunks))
}

func (g Generator) spriteVTT(spritePath string, stepSize float64, spriteChunks int) generateFn {
	return func(lockCtx *fsutil.LockContext, tmpFn string) error {
		spriteImage, err := os.Open(spritePath)
		if err != nil {
			return err
		}
		defer spriteImage.Close()
		spriteImageName := filepath.Base(spritePath)
		image, _, err := image.DecodeConfig(spriteImage)
		if err != nil {
			return err
		}

		gridSize := GetSpriteGridSize(spriteChunks)
		width := image.Width / gridSize
		height := image.Height / gridSize

		vttLines := []string{"WEBVTT", ""}
		for index := 0; index < spriteChunks; index++ {
			x := width * (index % gridSize)
			y := height * int(math.Floor(float64(index)/float64(gridSize)))
			start, end := float64(index)*stepSize, float64(index+1)*stepSize
			if g.Range.IsPart() {
				if index == spriteChunks-1 {
					end = g.Range.Duration(0)
				}
				// VTT cues use milliseconds. Avoid truncating a
				// cue by one millisecond after floating-point subtraction.
				start = math.Round(start*1000) / 1000
				end = math.Round(end*1000) / 1000
			}
			startTime := utils.GetVTTTime(start)
			endTime := utils.GetVTTTime(end)
			vttLines = append(vttLines, startTime+" --> "+endTime)
			vttLines = append(vttLines, fmt.Sprintf("%s#xywh=%d,%d,%d,%d", spriteImageName, x, y, width, height))
			vttLines = append(vttLines, "")
		}
		vtt := strings.Join(vttLines, "\n")

		return os.WriteFile(tmpFn, []byte(vtt), 0644)
	}
}

// TODO - move all sprite generation code here
// WIP
// func (g Generator) Sprite(ctx context.Context, videoFile *ffmpeg.VideoFile, hash string) error {
// 	input := videoFile.Path
// 	if err := g.generateSpriteImage(ctx, videoFile, hash); err != nil {
// 		return fmt.Errorf("generating sprite image for %s: %w", input, err)
// 	}

// 	output := g.ScenePaths.GetSpriteVttFilePath(hash)
// 	if !g.Overwrite {
// 		if exists, _ := fsutil.FileExists(output); exists {
// 			return nil
// 		}
// 	}

// 	if err := g.generateFile(ctx, g.ScenePaths, vttPattern, output, g.spriteVtt(input, screenshotOptions{
// 		Time:    at,
// 		Quality: screenshotQuality,
// 		// default Width is video width
// 	})); err != nil {
// 		return err
// 	}

// 	logger.Debug("created screenshot: ", output)

// 	return nil
// }

// func (g Generator) generateSpriteImage(ctx context.Context, videoFile *ffmpeg.VideoFile, hash string) error {
// 	output := g.ScenePaths.GetSpriteImageFilePath(hash)
// 	if !g.Overwrite {
// 		if exists, _ := fsutil.FileExists(output); exists {
// 			return nil
// 		}
// 	}

// 	var images []image.Image
// 	var err error
// 	if options.VideoDuration > 0 {
// 		images, err = g.generateSprites(ctx, input, options.VideoDuration)
// 	} else {
// 		images, err = g.generateSpritesSlow(ctx, input, options.FrameCount)
// 	}

// 	if len(images) == 0 {
// 		return errors.New("images slice is empty")
// 	}

// 	montage, err := g.combineSpriteImages(images)
// 	if err != nil {
// 		return err
// 	}

// 	if err := imaging.Save(montage, output); err != nil {
// 		return err
// 	}

// 	logger.Debug("created sprite image: ", output)

// 	return nil
// }

// func useSlowSeek(videoFile *ffmpeg.VideoFile) (bool, error) {
// 	// For files with small duration / low frame count  try to seek using frame number intead of seconds
// 	// some files can have FrameCount == 0, only use SlowSeek if duration < 5
// 	if videoFile.Duration < 5 || (videoFile.FrameCount > 0 && videoFile.FrameCount <= int64(spriteChunks)) {
// 		if videoFile.Duration <= 0 {
// 			return false, fmt.Errorf("duration(%.3f)/frame count(%d) invalid", videoFile.Duration, videoFile.FrameCount)
// 		}

// 		logger.Warnf("[generator] video %s too short (%.3fs, %d frames), using frame seeking", videoFile.Path, videoFile.Duration, videoFile.FrameCount)
// 		return true, nil
// 	}
// }

// func (g Generator) combineSpriteImages(images []image.Image) (image.Image, error) {
// 	// Combine all of the thumbnails into a sprite image
// 	width := images[0].Bounds().Size().X
// 	height := images[0].Bounds().Size().Y
// 	canvasWidth := width * spriteCols
// 	canvasHeight := height * spriteRows
// 	montage := imaging.New(canvasWidth, canvasHeight, color.NRGBA{})
// 	for index := 0; index < len(images); index++ {
// 		x := width * (index % spriteCols)
// 		y := height * int(math.Floor(float64(index)/float64(spriteRows)))
// 		img := images[index]
// 		montage = imaging.Paste(montage, img, image.Pt(x, y))
// 	}

// 	return montage, nil
// }

// func (g Generator) generateSprites(ctx context.Context, input string, videoDuration float64) ([]image.Image, error) {
// 	logger.Infof("[generator] generating sprite image for %s", input)
// 	// generate `ChunkCount` thumbnails
// 	stepSize := videoDuration / float64(spriteChunks)

// 	var images []image.Image
// 	for i := 0; i < spriteChunks; i++ {
// 		time := float64(i) * stepSize

// 		img, err := g.spriteScreenshot(ctx, input, time)
// 		if err != nil {
// 			return nil, err
// 		}
// 		images = append(images, img)
// 	}

// 	return images, nil
// }

// func (g Generator) generateSpritesSlow(ctx context.Context, input string, frameCount int) ([]image.Image, error) {
// 	logger.Infof("[generator] generating sprite image for %s (%d frames)", input, frameCount)

// 	stepFrame := float64(frameCount-1) / float64(spriteChunks)

// 	var images []image.Image
// 	for i := 0; i < spriteChunks; i++ {
// 		// generate exactly `ChunkCount` thumbnails, using duplicate frames if needed
// 		frame := math.Round(float64(i) * stepFrame)
// 		if frame >= math.MaxInt || frame <= math.MinInt {
// 			return nil, errors.New("invalid frame number conversion")
// 		}

// 		img, err := g.spriteScreenshotSlow(ctx, input, int(frame))
// 		if err != nil {
// 			return nil, err
// 		}
// 		images = append(images, img)
// 	}

// 	return images, nil
// }

// func (g Generator) spriteScreenshot(ctx context.Context, input string, seconds float64) (image.Image, error) {
// 	ssOptions := transcoder.ScreenshotOptions{
// 		OutputPath: "-",
// 		OutputType: transcoder.ScreenshotOutputTypeBMP,
// 		Width:      spriteScreenshotWidth,
// 	}

// 	args := transcoder.ScreenshotTime(input, seconds, ssOptions)

// 	return g.generateImage(ctx, args)
// }

// func (g Generator) spriteScreenshotSlow(ctx context.Context, input string, frame int) (image.Image, error) {
// 	ssOptions := transcoder.ScreenshotOptions{
// 		OutputPath: "-",
// 		OutputType: transcoder.ScreenshotOutputTypeBMP,
// 		Width:      spriteScreenshotWidth,
// 	}

// 	args := transcoder.ScreenshotFrame(input, frame, ssOptions)

// 	return g.generateImage(ctx, args)
// }

// func (g Generator) spriteVTT(videoFile ffmpeg.VideoFile, spriteImagePath string, slowSeek bool) generateFn {
// 	return func(ctx context.Context, tmpFn string) error {
// 		logger.Infof("[generator] generating sprite vtt for %s", input)

// 		spriteImage, err := os.Open(spriteImagePath)
// 		if err != nil {
// 			return err
// 		}
// 		defer spriteImage.Close()
// 		spriteImageName := filepath.Base(spriteImagePath)
// 		image, _, err := image.DecodeConfig(spriteImage)
// 		if err != nil {
// 			return err
// 		}
// 		width := image.Width / spriteCols
// 		height := image.Height / spriteRows

// 		var stepSize float64
// 		if !slowSeek {
// 			nthFrame = g.NumberOfFrames / g.ChunkCount
// 			stepSize = float64(g.Info.NthFrame) / g.Info.FrameRate
// 		} else {
// 			// for files with a low framecount (<ChunkCount) g.Info.NthFrame can be zero
// 			// so recalculate from scratch
// 			stepSize = float64(videoFile.FrameCount-1) / float64(spriteChunks)
// 			stepSize /= g.Info.FrameRate
// 		}

// 		vttLines := []string{"WEBVTT", ""}
// 		for index := 0; index < spriteChunks; index++ {
// 			x := width * (index % spriteCols)
// 			y := height * int(math.Floor(float64(index)/float64(spriteRows)))
// 			startTime := utils.GetVTTTime(float64(index) * stepSize)
// 			endTime := utils.GetVTTTime(float64(index+1) * stepSize)

// 			vttLines = append(vttLines, startTime+" --> "+endTime)
// 			vttLines = append(vttLines, fmt.Sprintf("%s#xywh=%d,%d,%d,%d", spriteImageName, x, y, width, height))
// 			vttLines = append(vttLines, "")
// 		}
// 		vtt := strings.Join(vttLines, "\n")

// 		return os.WriteFile(tmpFn, []byte(vtt), 0644)
// 	}
// }
