package generate

import (
	"testing"

	"github.com/stashapp/stash/pkg/ffmpeg"
	"github.com/stashapp/stash/pkg/models"
)

func TestFlatVRFilter(t *testing.T) {
	const end = ":out_stereo=2d:h_fov=100:v_fov=67.7:w=1280:h=720,setsar=1"
	sbs, tb, mono, squeezed := models.StereoModeEnumSBS, models.StereoModeEnumTB, models.StereoModeEnumMono, models.StereoModeEnumSBSSqueezedLeft

	for _, tt := range []struct {
		name          string
		projection    models.ProjectionEnum
		stereo        *models.StereoModeEnum
		width, height int
		want          ffmpeg.VideoFilter
	}{
		{"nothing known", "", nil, 1920, 1080, ""},
		{"3D, but maybe not VR", "", &sbs, 1920, 1080, ""},
		{"flat", models.ProjectionEnumFlat, nil, 1920, 1080, ""},
		{"flat 3D", models.ProjectionEnumFlat, &sbs, 1920, 1080, ""},
		{"format that can't be converted", models.ProjectionEnumMKX200Raw, &sbs, 5760, 2880, ""},
		{"180 degrees", models.ProjectionEnumDome, &sbs, 5760, 2880, "v360=input=hequirect:output=flat:in_stereo=sbs" + end},
		{"180 degrees, by its shape", models.ProjectionEnumDome, nil, 5760, 2880, "v360=input=hequirect:output=flat:in_stereo=sbs" + end},
		{"180 degrees, one eye", models.ProjectionEnumDome, nil, 2880, 2880, "v360=input=hequirect:output=flat:in_stereo=2d" + end},
		{"180 degrees, squeezed", models.ProjectionEnumDome, &squeezed, 3840, 3840, "v360=input=hequirect:output=flat:in_stereo=sbs" + end},
		{"360 degrees", models.ProjectionEnumSphere, &tb, 4096, 4096, "v360=input=equirect:output=flat:in_stereo=tb" + end},
		{"360 degrees, by its shape", models.ProjectionEnumSphere, nil, 4096, 4096, "v360=input=equirect:output=flat:in_stereo=tb" + end},
		{"360 degrees, one eye", models.ProjectionEnumSphere, nil, 4096, 2048, "v360=input=equirect:output=flat:in_stereo=2d" + end},
		{"360 degrees, mono", models.ProjectionEnumEquirectangular, &mono, 4096, 2048, "v360=input=equirect:output=flat:in_stereo=2d" + end},
		{"equirectangular side by side", models.ProjectionEnumEquirectangular, &sbs, 5760, 2880, "v360=input=hequirect:output=flat:in_stereo=sbs" + end},
		{"equirectangular side by side, 360 degrees", models.ProjectionEnumEquirectangular, &sbs, 4096, 1024, "v360=input=equirect:output=flat:in_stereo=sbs" + end},
		{"equirectangular side by side, squeezed 360 degrees", models.ProjectionEnumEquirectangular, &squeezed, 4096, 2048, "v360=input=equirect:output=flat:in_stereo=sbs" + end},
		{"equirectangular top and bottom", models.ProjectionEnumEquirectangular, &tb, 2880, 5760, "v360=input=hequirect:output=flat:in_stereo=tb" + end},
		{"equirectangular top and bottom, 360 degrees", models.ProjectionEnumEquirectangular, &tb, 4096, 4096, "v360=input=equirect:output=flat:in_stereo=tb" + end},
		{"equirectangular, square", models.ProjectionEnumEquirectangular, &mono, 2880, 2880, "v360=input=hequirect:output=flat:in_stereo=2d" + end},
		{"equirectangular, by its shape", models.ProjectionEnumEquirectangular, nil, 5760, 2880, "v360=input=hequirect:output=flat:in_stereo=sbs" + end},
		{"fisheye", models.ProjectionEnumMKX200, &sbs, 5760, 2880, "v360=input=fisheye:ih_fov=200:iv_fov=200:output=flat:in_stereo=sbs" + end},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &models.VideoFile{BaseFile: &models.BaseFile{}, Width: tt.width, Height: tt.height, StereoMode: tt.stereo}
			if tt.projection != "" {
				f.Projection = &tt.projection
			}
			if got := FlatVRFilter(f); got != tt.want {
				t.Errorf("FlatVRFilter() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPreviewVideoFilterFlatVR(t *testing.T) {
	g := Generator{Encoder: &ffmpeg.FFMpeg{}, SampleAspectRatio: 2, FlatVR: "v360=x"}
	for codec, want := range map[ffmpeg.VideoCodec]ffmpeg.VideoFilter{
		ffmpeg.VideoCodecLibX264: "v360=x,scale=-2:360",
		// decoded in software, then sent to the graphics card
		ffmpeg.VideoCodecV264: "v360=x,format=nv12,hwupload,scale_vaapi=-2:360",
	} {
		got, fullhw := g.previewVideoFilter(codec, 5760, 2880, 640, true)
		if got != want || fullhw {
			t.Errorf("previewVideoFilter(%v) = %q, %v; want %q, false", codec, got, fullhw, want)
		}
	}
}
