package manager

import (
	"github.com/stashapp/stash/pkg/ffmpeg"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/scene/generate"
)

// flatVRFilter returns the filter to generate a normal picture from a VR video.
// It's empty if this is turned off, or if the file isn't VR.
func flatVRFilter(f *models.VideoFile) ffmpeg.VideoFilter {
	if f == nil || !instance.Config.GetFlatVRPreviews() {
		return ""
	}
	return generate.FlatVRFilter(f)
}
