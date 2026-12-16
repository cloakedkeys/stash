package image

import (
	"bytes"
	stdimage "image"
	"image/color"
	"image/png"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFitAndSave(t *testing.T) {
	src := stdimage.NewNRGBA(stdimage.Rect(0, 0, 200, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
		}
	}

	fitted := Fit(src, 100, 100)
	require.Equal(t, 100, fitted.Bounds().Dx())
	require.Equal(t, 50, fitted.Bounds().Dy())

	unchanged := Fit(src, 400, 400)
	require.Equal(t, 200, unchanged.Bounds().Dx())
	require.Equal(t, 100, unchanged.Bounds().Dy())

	outJPG := filepath.Join(t.TempDir(), "sprite.jpg")
	require.NoError(t, Save(fitted, outJPG))

	outPNG := filepath.Join(t.TempDir(), "sprite.png")
	require.NoError(t, Save(fitted, outPNG))
}

func TestDecodeAutoOrientPNGAndMalformedEXIF(t *testing.T) {
	src := stdimage.NewNRGBA(stdimage.Rect(0, 0, 8, 4))
	src.SetNRGBA(0, 0, color.NRGBA{R: 10, G: 20, B: 30, A: 128})
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, src))

	decoded, err := DecodeAutoOrient(buf.Bytes())
	require.NoError(t, err)
	require.Equal(t, 8, decoded.Bounds().Dx())
	require.Equal(t, 4, decoded.Bounds().Dy())
	require.False(t, decoded.Opaque())

	// Malformed/truncated EXIF must never panic
	require.Equal(t, 1, readJPEGExifOrientation([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x04}))
	require.Equal(t, 1, parseTIFFOrientation([]byte("II*\x00\xFF\xFF\xFF\xFF")))
}
