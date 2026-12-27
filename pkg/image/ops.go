package image

import (
	"bytes"
	"encoding/binary"
	"fmt"
	stdimage "image"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
)

// DecodeAutoOrient decodes an image from data using the standard library image
// decoders and applies JPEG EXIF orientation (tags 1-8) when present.
func DecodeAutoOrient(data []byte) (*stdimage.NRGBA, error) {
	src, format, err := stdimage.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	nrgba := toNRGBA(src)
	if format == "jpeg" {
		if orient := readJPEGExifOrientation(data); orient >= 2 && orient <= 8 {
			nrgba = applyOrientation(nrgba, orient)
		}
	}
	return nrgba, nil
}

// Fit scales src down to fit within maxWidth x maxHeight while preserving
// aspect ratio. If src already fits, a copy as *image.NRGBA is returned.
func Fit(src stdimage.Image, maxWidth, maxHeight int) *stdimage.NRGBA {
	if maxWidth <= 0 || maxHeight <= 0 {
		return stdimage.NewNRGBA(stdimage.Rectangle{})
	}
	b := src.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW <= 0 || srcH <= 0 {
		return stdimage.NewNRGBA(stdimage.Rectangle{})
	}
	if srcW <= maxWidth && srcH <= maxHeight {
		return toNRGBA(src)
	}

	ratioW := float64(maxWidth) / float64(srcW)
	ratioH := float64(maxHeight) / float64(srcH)
	ratio := math.Min(ratioW, ratioH)

	dstW := int(math.Round(float64(srcW) * ratio))
	dstH := int(math.Round(float64(srcH) * ratio))
	if dstW < 1 {
		dstW = 1
	}
	if dstH < 1 {
		dstH = 1
	}

	dst := stdimage.NewNRGBA(stdimage.Rect(0, 0, dstW, dstH))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, xdraw.Over, nil)
	return dst
}

// Save encodes img to filename as JPEG or PNG based on its file extension.
func Save(img stdimage.Image, filename string) error {
	f, err := os.Create(filename)
	if err != nil {
		return err
	}

	var encErr error
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".jpg", ".jpeg":
		encErr = jpeg.Encode(f, img, &jpeg.Options{Quality: 95})
	case ".png":
		encErr = png.Encode(f, img)
	default:
		_ = f.Close()
		return fmt.Errorf("unsupported image format for %s", filename)
	}
	closeErr := f.Close()
	if encErr != nil {
		return encErr
	}
	return closeErr
}

func toNRGBA(src stdimage.Image) *stdimage.NRGBA {
	if nrgba, ok := src.(*stdimage.NRGBA); ok && nrgba.Rect.Min == (stdimage.Point{}) {
		return nrgba
	}
	b := src.Bounds()
	dst := stdimage.NewNRGBA(stdimage.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}

// readJPEGExifOrientation safely extracts the EXIF Orientation tag (0x0112)
// from a JPEG APP1 segment with strict bounds checking. Returns 1 on any error.
func readJPEGExifOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	pos := 2
	for pos+4 <= len(data) {
		if data[pos] != 0xFF {
			return 1
		}
		marker := data[pos+1]
		if marker == 0xDA || marker == 0xD9 { // SOS or EOI
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(data[pos+2 : pos+4]))
		if segLen < 2 || pos+2+segLen > len(data) {
			return 1
		}
		if marker == 0xE1 { // APP1
			seg := data[pos+4 : pos+2+segLen]
			if len(seg) >= 14 && string(seg[:6]) == "Exif\x00\x00" {
				if orient := parseTIFFOrientation(seg[6:]); orient >= 1 && orient <= 8 {
					return orient
				}
			}
		}
		pos += 2 + segLen
	}
	return 1
}

func parseTIFFOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(tiff[2:4]) != 42 {
		return 1
	}
	ifdOffset := int(order.Uint32(tiff[4:8]))
	if ifdOffset < 8 || ifdOffset+2 > len(tiff) {
		return 1
	}
	numEntries := int(order.Uint16(tiff[ifdOffset : ifdOffset+2]))
	entryPos := ifdOffset + 2
	for i := 0; i < numEntries; i++ {
		if entryPos+12 > len(tiff) {
			return 1
		}
		tag := order.Uint16(tiff[entryPos : entryPos+2])
		if tag == 0x0112 { // Orientation
			val := int(order.Uint16(tiff[entryPos+8 : entryPos+10]))
			if val >= 1 && val <= 8 {
				return val
			}
			return 1
		}
		entryPos += 12
	}
	return 1
}

func applyOrientation(src *stdimage.NRGBA, orient int) *stdimage.NRGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	switch orient {
	case 2: // Flip horizontal
		dst := stdimage.NewNRGBA(stdimage.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.SetNRGBA(w-1-x, y, src.NRGBAAt(x, y))
			}
		}
		return dst
	case 3: // Rotate 180
		dst := stdimage.NewNRGBA(stdimage.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.SetNRGBA(w-1-x, h-1-y, src.NRGBAAt(x, y))
			}
		}
		return dst
	case 4: // Flip vertical
		dst := stdimage.NewNRGBA(stdimage.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.SetNRGBA(x, h-1-y, src.NRGBAAt(x, y))
			}
		}
		return dst
	case 5: // Transpose
		dst := stdimage.NewNRGBA(stdimage.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.SetNRGBA(y, x, src.NRGBAAt(x, y))
			}
		}
		return dst
	case 6: // Rotate 90 CW
		dst := stdimage.NewNRGBA(stdimage.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.SetNRGBA(h-1-y, x, src.NRGBAAt(x, y))
			}
		}
		return dst
	case 7: // Transverse
		dst := stdimage.NewNRGBA(stdimage.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.SetNRGBA(h-1-y, w-1-x, src.NRGBAAt(x, y))
			}
		}
		return dst
	case 8: // Rotate 270 CW (90 CCW)
		dst := stdimage.NewNRGBA(stdimage.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.SetNRGBA(y, w-1-x, src.NRGBAAt(x, y))
			}
		}
		return dst
	default:
		return src
	}
}
