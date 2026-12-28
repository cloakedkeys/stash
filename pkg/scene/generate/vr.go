package generate

import (
	"fmt"

	"github.com/stashapp/stash/pkg/ffmpeg"
	"github.com/stashapp/stash/pkg/models"
)

// The flat view of a VR video is 16:9, and shows about what's in front of the
// viewer.
const (
	flatVRWidth  = 1280
	flatVRHeight = 720
	flatVRHFov   = 100
	flatVRVFov   = 67.7
)

// how FFmpeg names the projections, with the angle of a fisheye lens
var vrFisheyeAngles = map[models.ProjectionEnum]int{
	models.ProjectionEnumFisheye:    180,
	models.ProjectionEnumFisheye190: 190,
	models.ProjectionEnumRF52:       190,
	models.ProjectionEnumMKX200:     200,
	models.ProjectionEnumMKX220:     220,
	models.ProjectionEnumVRCA220:    220,
}

// FlatVRFilter returns the filter that makes a normal picture from a VR video,
// of what one eye sees in front. It's empty if the details of the file
// don't say that it's VR, or if FFmpeg can't convert its format.
func FlatVRFilter(f *models.VideoFile) ffmpeg.VideoFilter {
	if f.Projection == nil {
		return ""
	}
	stereo, ok := vrStereo(f)
	if !ok {
		return ""
	}

	input := ""
	switch projection := *f.Projection; projection {
	case models.ProjectionEnumDome:
		input = "hequirect"
	case models.ProjectionEnumSphere:
		input = "equirect"
	case models.ProjectionEnumEquirectangular:
		// The angle isn't known. For each eye, half of the sphere is square, and
		// all of it twice as wide as high.
		input = "hequirect"
		if vrEyeShape(f, stereo) > 1.5 {
			input = "equirect"
		}
	default:
		angle, ok := vrFisheyeAngles[projection]
		if !ok {
			return ""
		}
		input = fmt.Sprintf("fisheye:ih_fov=%d:iv_fov=%[1]d", angle)
	}

	return ffmpeg.VideoFilter(fmt.Sprintf(
		// v360 keeps the shape of the pixels, which doesn't fit the new picture
		"v360=input=%s:output=flat:in_stereo=%s:out_stereo=2d:h_fov=%d:v_fov=%g:w=%d:h=%d,setsar=1",
		input, stereo, flatVRHFov, flatVRVFov, flatVRWidth, flatVRHeight))
}

// vrEyeShape returns the width divided by the height of the picture for one eye,
// as it's shown. A squeezed one is stretched to the size of the whole video.
func vrEyeShape(f *models.VideoFile, stereo string) float64 {
	shape := float64(f.Width) / float64(f.Height)
	if f.StereoMode != nil {
		switch *f.StereoMode {
		case models.StereoModeEnumSBSSqueezedLeft, models.StereoModeEnumSBSSqueezedRight,
			models.StereoModeEnumTBSqueezedLeft, models.StereoModeEnumTBSqueezedRight:
			return shape
		}
	}
	switch stereo {
	case "sbs":
		return shape / 2
	case "tb":
		return shape * 2
	}
	return shape
}

// vrStereo returns how the pictures for the two eyes are arranged.
func vrStereo(f *models.VideoFile) (string, bool) {
	if f.StereoMode != nil {
		switch *f.StereoMode {
		case models.StereoModeEnumMono:
			return "2d", true
		case models.StereoModeEnumSBS, models.StereoModeEnumSBSRight,
			models.StereoModeEnumSBSSqueezedLeft, models.StereoModeEnumSBSSqueezedRight:
			return "sbs", true
		case models.StereoModeEnumTB, models.StereoModeEnumTBRight,
			models.StereoModeEnumTBSqueezedLeft, models.StereoModeEnumTBSqueezedRight:
			return "tb", true
		default:
			return "", false
		}
	}

	if f.Width <= 0 || f.Height <= 0 {
		return "", false
	}

	// The shape of the video tells it. For one eye, it's square for half of the
	// sphere, and twice as wide as high for all of it.
	shape := float64(f.Width) / float64(f.Height)
	if *f.Projection == models.ProjectionEnumSphere {
		shape /= 2
	}
	switch {
	case shape > 1.5:
		return "sbs", true
	case shape < 0.75:
		return "tb", true
	default:
		return "2d", true
	}
}
