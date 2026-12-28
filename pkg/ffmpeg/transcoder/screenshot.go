package transcoder

import "github.com/stashapp/stash/pkg/ffmpeg"

type ScreenshotOptions struct {
	OutputPath string
	OutputType ScreenshotOutputType

	// Quality is the quality scale. See https://ffmpeg.org/ffmpeg.html#Main-options
	Quality int

	// Width is the width to scale the screenshot to. If 0, no scaling will be applied.
	Width int
	// Height is the height to scale the screenshot to. If 0, no scaling will be applied.
	// Not used if Width is set.
	Height int

	// Verbosity is the logging verbosity. Defaults to LogLevelError if not set.
	Verbosity ffmpeg.LogLevel

	// SampleAspectRatio is the pixel ratio after automatic rotation; zero means unknown.
	SampleAspectRatio float64

	// Filter changes the picture before it's scaled. Its pixels must be square.
	Filter ffmpeg.VideoFilter

	UseSelectFilter bool

	// SlowSeek uses accurate seek by placing -ss after the input.
	SlowSeek bool

	// Duration caps a ranged screenshot at the scene end. Zero keeps legacy arguments.
	Duration float64

	// FFMpegVersion selects version-specific arguments. Used by ScreenshotFrame.
	FFMpegVersion ffmpeg.Version
}

func (o *ScreenshotOptions) setDefaults() {
	if o.Verbosity == "" {
		o.Verbosity = ffmpeg.LogLevelError
	}
}

type ScreenshotOutputType struct {
	codec  *ffmpeg.VideoCodec
	format ffmpeg.Format
}

func (t ScreenshotOutputType) Args() []string {
	var ret []string
	if t.codec != nil {
		ret = append(ret, t.codec.Args()...)
	}
	if t.format != "" {
		ret = append(ret, t.format.Args()...)
	}

	return ret
}

var (
	ScreenshotOutputTypeImage2 = ScreenshotOutputType{
		format: "image2",
	}
	ScreenshotOutputTypeBMP = ScreenshotOutputType{
		codec:  &ffmpeg.VideoCodecBMP,
		format: "rawvideo",
	}
)

func ScreenshotTime(input string, t float64, options ScreenshotOptions) ffmpeg.Args {
	options.setDefaults()

	var args ffmpeg.Args
	args = args.LogLevel(options.Verbosity)
	args = args.Overwrite()

	if !options.SlowSeek {
		args = args.Seek(t)
	}
	args = args.Input(input)
	if options.SlowSeek {
		args = args.Seek(t)
	}
	if options.Duration > 0 {
		args = args.Duration(options.Duration)
	}
	args = args.VideoFrames(1)

	if options.Quality > 0 {
		args = args.FixedQualityScaleVideo(options.Quality)
	}

	vf := options.Filter
	if vf == "" {
		vf = vf.SquarePixels(options.SampleAspectRatio)
	}

	if options.Width > 0 {
		vf = vf.ScaleWidth(options.Width)
	} else if options.Height > 0 {
		vf = vf.ScaleHeight(options.Height)
	}

	args = args.VideoFilter(vf)

	args = args.AppendArgs(options.OutputType)
	args = args.Output(options.OutputPath)

	return args
}

// ScreenshotFrame uses the select filter to get a single frame from the video.
// It is very slow and should only be used for files with very small duration in secs / frame count.
func ScreenshotFrame(input string, frame int, options ScreenshotOptions) ffmpeg.Args {
	options.setDefaults()

	var args ffmpeg.Args
	args = args.LogLevel(options.Verbosity)
	args = args.Overwrite()

	args = args.Input(input)
	args = args.VideoFrames(1)

	args = args.VSync(ffmpeg.VSyncMethodPassthrough, options.FFMpegVersion)

	var vf ffmpeg.VideoFilter
	// keep only frame number options.Frame)
	vf = vf.Select(frame)
	if options.Filter != "" {
		vf = vf.Append(string(options.Filter))
	} else {
		vf = vf.SquarePixels(options.SampleAspectRatio)
	}

	if options.Width > 0 {
		vf = vf.ScaleWidth(options.Width)
	} else if options.Height > 0 {
		vf = vf.ScaleHeight(options.Height)
	}

	args = args.VideoFilter(vf)

	args = args.AppendArgs(options.OutputType)
	args = args.Output(options.OutputPath)

	return args
}
