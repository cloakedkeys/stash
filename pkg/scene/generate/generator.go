// Package generate provides functions to generate media assets from scenes.
package generate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	stashExec "github.com/stashapp/stash/pkg/exec"
	"github.com/stashapp/stash/pkg/ffmpeg"
	"github.com/stashapp/stash/pkg/fsutil"
)

const (
	mp4Pattern  = "*.mp4"
	webpPattern = "*.webp"
	jpgPattern  = "*.jpg"
	txtPattern  = "*.txt"
	vttPattern  = "*.vtt"
)

type Paths interface {
	TempFile(pattern string) (*os.File, error)
}

type MarkerPaths interface {
	Paths

	GetVideoPreviewPath(checksum string, seconds int) string
	GetWebpPreviewPath(checksum string, seconds int) string
	GetScreenshotPath(checksum string, seconds int) string
}

type ScenePaths interface {
	Paths

	GetVideoPreviewPath(checksum string) string
	GetWebpPreviewPath(checksum string) string

	GetSpriteImageFilePath(checksum string) string
	GetSpriteVttFilePath(checksum string) string

	GetTranscodePath(checksum string) string
}

type FFMpegConfig interface {
	GetGenerationThreads() int
	GetTranscodeInputArgs() []string
	GetTranscodeOutputArgs() []string
	GetGenerationHardwareAcceleration() bool
}

type videoProber interface {
	NewVideoFile(string) (*ffmpeg.VideoFile, error)
}

type Generator struct {
	Encoder      *ffmpeg.FFMpeg
	FFProbe      videoProber
	FFMpegConfig FFMpegConfig
	LockManager  *fsutil.ReadLockManager
	MarkerPaths  MarkerPaths
	ScenePaths   ScenePaths
	Overwrite    bool

	// Range limits generation to a scene within its source file.
	Range ffmpeg.StreamRange

	// SampleAspectRatio is the source pixel ratio after automatic rotation.
	SampleAspectRatio float64

	// FlatVR makes a normal picture from a VR video. See FlatVRFilter.
	FlatVR ffmpeg.VideoFilter
}

type generateFn func(lockCtx *fsutil.LockContext, tmpFn string) error

func (g Generator) tempFile(p Paths, pattern string) (*os.File, error) {
	tmpFile, err := p.TempFile(pattern) // tmp output in case the process ends abruptly
	if err != nil {
		return nil, fmt.Errorf("creating temporary file: %w", err)
	}
	_ = tmpFile.Close()
	return tmpFile, err
}

func (g *Generator) DetermineCodecAndHW(ctx context.Context, path string, width, height, targetHeight int) (ffmpeg.VideoCodec, bool) {
	codec := ffmpeg.VideoCodecLibX264
	fullhw := false
	if g.FFMpegConfig.GetGenerationHardwareAcceleration() {
		codec = g.Encoder.HWCodecGenerateCompatible(codec)
		fullhw = codec != ffmpeg.VideoCodecLibX264 &&
			g.Encoder.HWCanFullHWTranscode(ctx, codec, path, width, height, targetHeight)
	}
	return codec, fullhw
}

// previewVideoFilter scales using display dimensions. Anamorphic sources use
// software decoding so square-pixel normalization runs before hardware upload.
func (g Generator) previewVideoFilter(codec ffmpeg.VideoCodec, width, height, targetWidth int, fullhw bool) (ffmpeg.VideoFilter, bool) {
	if g.FlatVR != "" {
		// this only runs in software, so decoding has to as well
		targetHeight := ffmpeg.ScaledShortSide(flatVRWidth, flatVRHeight, targetWidth)
		filter := g.Encoder.HWMaxResFilter(codec, flatVRWidth, flatVRHeight, targetHeight, false)
		if filter == "" {
			return g.FlatVR, false
		}
		return g.FlatVR.Append(string(filter)), false
	}

	width, height = ffmpeg.SquarePixelDimensions(width, height, g.SampleAspectRatio)
	targetHeight := ffmpeg.ScaledShortSide(width, height, targetWidth)
	var normalize ffmpeg.VideoFilter
	normalize = normalize.SquarePixels(g.SampleAspectRatio)
	if normalize != "" {
		fullhw = false
	}
	filter := g.Encoder.HWMaxResFilter(codec, width, height, targetHeight, fullhw)
	if normalize != "" {
		if filter != "" {
			normalize = normalize.Append(string(filter))
		}
		filter = normalize
	}
	return filter, fullhw
}

// generateFile performs a generate operation by generating a temporary file using p and pattern, then
// moving it to output on success.
func (g Generator) generateFile(lockCtx *fsutil.LockContext, p Paths, pattern string, output string, generateFn generateFn) error {
	tmpFile, err := g.tempFile(p, pattern) // tmp output in case the process ends abruptly
	if err != nil {
		return err
	}

	tmpFn := tmpFile.Name()
	defer func() {
		_ = os.Remove(tmpFn)
	}()

	if err := generateFn(lockCtx, tmpFn); err != nil {
		return err
	}

	// check if generated empty file
	stat, err := os.Stat(tmpFn)
	if err != nil {
		return fmt.Errorf("error getting file stat: %w", err)
	}

	if stat.Size() == 0 {
		return fmt.Errorf("ffmpeg command produced no output")
	}

	// in the hash layout, the output's folder may not exist yet
	if err := fsutil.EnsureDirAll(filepath.Dir(output)); err != nil {
		return fmt.Errorf("creating folder for %s: %w", output, err)
	}

	if err := fsutil.SafeMove(tmpFn, output); err != nil {
		return fmt.Errorf("moving %s to %s failed: %w", tmpFn, output, err)
	}

	return nil
}

// generateBytes performs a generate operation by generating a temporary file using p and pattern, returns the contents, then deletes it.
func (g Generator) generateBytes(lockCtx *fsutil.LockContext, p Paths, pattern string, generateFn generateFn) ([]byte, error) {
	tmpFile, err := g.tempFile(p, pattern) // tmp output in case the process ends abruptly
	if err != nil {
		return nil, err
	}

	tmpFn := tmpFile.Name()
	defer func() {
		_ = os.Remove(tmpFn)
	}()

	if err := generateFn(lockCtx, tmpFn); err != nil {
		return nil, err
	}

	defer os.Remove(tmpFn)
	return os.ReadFile(tmpFn)
}

// generate runs ffmpeg with the given args and waits for it to finish.
// Returns an error if the command fails. If the command fails, the return
// value will be of type *exec.ExitError.
func (g Generator) generate(ctx *fsutil.LockContext, args []string) error {
	cmd := g.Encoder.Command(ctx, args)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := stashExec.Start(cmd); err != nil {
		return fmt.Errorf("error starting command: %w", err)
	}

	wait := ctx.AttachCommand(cmd)

	if err := wait(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitErr.Stderr = stderr.Bytes()
			err = exitErr
		}
		return fmt.Errorf("error running ffmpeg command <%s>: %w", strings.Join(args, " "), err)
	}

	return nil
}

// GenerateOutput runs ffmpeg with the given args and returns it standard output.
func (g Generator) generateOutput(lockCtx *fsutil.LockContext, args []string) ([]byte, error) {
	cmd := g.Encoder.Command(lockCtx, args)

	var stdout bytes.Buffer
	cmd.Stdout = &stdout

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := stashExec.Start(cmd); err != nil {
		return nil, fmt.Errorf("error starting command: %w", err)
	}

	wait := lockCtx.AttachCommand(cmd)

	if err := wait(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitErr.Stderr = stderr.Bytes()
			err = exitErr
		}
		return nil, fmt.Errorf("error running ffmpeg command <%s>: %w", strings.Join(args, " "), err)
	}

	if stdout.Len() == 0 {
		return nil, fmt.Errorf("ffmpeg command produced no output: <%s>", strings.Join(args, " "))
	}

	return stdout.Bytes(), nil
}
