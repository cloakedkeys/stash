package embedded

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCleanASSText(t *testing.T) {
	cue := func(text string) string { return "WEBVTT\n\n00:01.000 --> 00:02.000\n" + text + "\n" }

	for _, text := range []string{
		"Hello, <i>world</i>\nsecond line",
		// not drawings
		"I'm 5 and he is 10",
		"5 m 10 cm",
		"km 0 0",
	} {
		assert.Equal(t, cue(text), cleanASSText(cue(text)))
	}

	assert.Equal(t, cue("a b"), cleanASSText(cue(`a\hb`)))
	assert.Equal(t, cue("A sign with a drawing"), cleanASSText(cue("A sign m 0 0 l 5 5 with a drawing")))
	assert.Equal(t, cue("text"), cleanASSText(cue("m 0 0 l 100 0 100.5 -100 b 1 2 3 4 5 6\ntext")))
	assert.Equal(t, "WEBVTT\n", cleanASSText(cue("m 0 0 l 100 0 100 100 0 100")))
}

const assHeader = `[Script Info]
ScriptType: v4.00+

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Default,Arial,40,&H00FFFFFF,&H0,&H0,&H0,0,0,0,0,100,100,0,0,1,1,0,2,10,10,10,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
`

// #1164: an .ass file next to a video goes through the same conversion as an
// embedded one.
func TestRealFFMpegASSFile(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not found")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe not found")
	}

	source := filepath.Join(t.TempDir(), "video.en.ass")
	require.NoError(t, os.WriteFile(source, []byte(assHeader+
		`Comment: 0,0:00:00.00,0:00:09.00,Default,,0,0,0,,not shown
Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Hello, {\i1}world{\i0}\Nsecond\hline
Dialogue: 0,0:00:02.00,0:00:03.00,Default,,0,0,0,,{\p1}m 0 0 l 100 0 100 100 0 100{\p0}
Dialogue: 0,0:00:03.00,0:00:04.00,Default,,0,0,0,,{\k20}Ka{\k30}ra{\k10}oke
`), 0600))

	c := Cache{Dir: filepath.Join(t.TempDir(), "cache"), Source: source, FileID: "1", FFMpeg: ffmpeg, FFProbe: ffprobe}
	target, err := c.Extract(context.Background(), 0)
	require.NoError(t, err)
	got, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, `WEBVTT

00:01.000 --> 00:02.000
Hello, <i>world</i>
second line

00:03.000 --> 00:04.000
Karaoke
`, string(got))
}
