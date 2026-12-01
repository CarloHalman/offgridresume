package resume

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	// maxPhotoSide is the longest side a picture keeps. The page shows it at 600 pixels, so a
	// bigger one only costs time and memory in the tab.
	maxPhotoSide = 1200
	// maxPhotoPixels is the most a picture may hold before it is refused unread: decoding it
	// would take longer than the tab can spare, or more memory than it has.
	maxPhotoPixels = 64_000_000

	errPhotoFormat = appErr("This picture format is not supported. Use JPEG, PNG or WebP.")
	errPhotoSize   = appErr("This picture is too large. Use one under 64 megapixels.")
	errPhotoRead   = appErr("This picture could not be read.")
)

// normalizePhoto turns what the picker sent into a picture the cropper can take as it is: the
// right way up, on a white background where it had none, at most maxPhotoSide pixels on the
// long side. A picture that already is all of that comes back unchanged and is not decoded
// beyond its header. The browser does the same work before it sends a picture; this is the
// same rule for a picture that arrives some other way.
func normalizePhoto(src []byte) ([]byte, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(src))
	if err != nil {
		return nil, errPhotoFormat
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width*cfg.Height > maxPhotoPixels {
		return nil, errPhotoSize
	}
	orient := 1
	if format == "jpeg" {
		orient = exifOrientation(src)
	}
	opaque := cfg.ColorModel == color.YCbCrModel || cfg.ColorModel == color.GrayModel ||
		cfg.ColorModel == color.Gray16Model || cfg.ColorModel == color.CMYKModel
	if orient == 1 && opaque && max(cfg.Width, cfg.Height) <= maxPhotoSide {
		return src, nil
	}
	img, _, err := image.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, errPhotoRead
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if k := float64(maxPhotoSide) / float64(max(w, h)); k < 1 {
		w, h = max(1, int(float64(w)*k)), max(1, int(float64(h)*k))
	}
	// White first, then the picture over it: a transparent PNG or WebP gets a white
	// background instead of the black it would come out as in a JPEG.
	flat := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
	xdraw.CatmullRom.Scale(flat, flat.Bounds(), img, b, xdraw.Over, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, upright(flat, orient), &jpeg.Options{Quality: 92}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// upright turns a picture the way its EXIF orientation says it is meant to be seen. 1 is as
// stored, 2 to 4 mirror or turn it half way, 5 to 8 turn it by a quarter and swap its sides.
func upright(src *image.RGBA, orient int) *image.RGBA {
	if orient < 2 || orient > 8 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := w, h
	if orient >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range dh {
		for x := range dw {
			var sx, sy int
			switch orient {
			case 2:
				sx, sy = w-1-x, y
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			}
			dst.SetRGBA(x, y, src.RGBAAt(sx, sy))
		}
	}
	return dst
}

// exifOrientation reads the orientation tag from the EXIF block of a JPEG: 1 to 8, and 1 when
// there is none or it cannot be read. Phones store the picture as the sensor saw it and put
// the turn in this tag, and the decoder in the standard library ignores it.
func exifOrientation(b []byte) int {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return 1
	}
	for i := 2; i+4 <= len(b); {
		if b[i] != 0xFF {
			return 1
		}
		marker := b[i+1]
		if marker == 0xD8 || marker == 0x01 || marker >= 0xD0 && marker <= 0xD7 {
			i += 2
			continue
		}
		if marker == 0xDA || marker == 0xD9 { // image data starts: no EXIF came before it
			return 1
		}
		n := int(binary.BigEndian.Uint16(b[i+2:]))
		if n < 2 || i+2+n > len(b) {
			return 1
		}
		if seg := b[i+4 : i+2+n]; marker == 0xE1 && bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
			return tiffOrientation(seg[6:])
		}
		i += 2 + n
	}
	return 1
}

func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	ifd := int(bo.Uint32(t[4:]))
	if ifd < 8 || ifd+2 > len(t) {
		return 1
	}
	count := int(bo.Uint16(t[ifd:]))
	for k := range count {
		e := ifd + 2 + 12*k
		if e+12 > len(t) {
			return 1
		}
		if bo.Uint16(t[e:]) == 0x0112 { // Orientation, a SHORT
			if o := int(bo.Uint16(t[e+8:])); o >= 1 && o <= 8 {
				return o
			}
			return 1
		}
	}
	return 1
}
