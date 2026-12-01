package resume

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/url"
	"strings"
	"testing"
)

// A 16 by 16 WebP picture of a flat red, made by a standard encoder.
const tinyWebP = "UklGRjoAAABXRUJQVlA4IC4AAACwAQCdASoQABAAAUAmJaACdLoABDAAAP7x3I/4DdfFtMv/vYL/3YL/3YL/WwAA"

var (
	red  = color.RGBA{220, 30, 30, 255}
	blue = color.RGBA{30, 30, 220, 255}
)

// halves is a w by h picture, the left half red and the right half blue.
func halves(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if x < w/2 {
				img.SetRGBA(x, y, red)
			} else {
				img.SetRGBA(x, y, blue)
			}
		}
	}
	return img
}

func jpegBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// withOrientation puts an EXIF block holding the orientation tag right after the start of a JPEG,
// the way a phone does.
func withOrientation(t *testing.T, jpg []byte, o uint16) []byte {
	t.Helper()
	var tiff bytes.Buffer
	tiff.WriteString("MM")
	binary.Write(&tiff, binary.BigEndian, uint16(42))
	binary.Write(&tiff, binary.BigEndian, uint32(8))
	binary.Write(&tiff, binary.BigEndian, uint16(1)) // one entry
	binary.Write(&tiff, binary.BigEndian, uint16(0x0112))
	binary.Write(&tiff, binary.BigEndian, uint16(3)) // SHORT
	binary.Write(&tiff, binary.BigEndian, uint32(1))
	binary.Write(&tiff, binary.BigEndian, o)
	binary.Write(&tiff, binary.BigEndian, uint16(0))
	binary.Write(&tiff, binary.BigEndian, uint32(0)) // no next IFD
	seg := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	var out bytes.Buffer
	out.Write(jpg[:2])
	out.Write([]byte{0xFF, 0xE1})
	binary.Write(&out, binary.BigEndian, uint16(len(seg)+2))
	out.Write(seg)
	out.Write(jpg[2:])
	return out.Bytes()
}

// uploadPhoto posts a picture the way the browser does and returns the stored picture.
func uploadPhoto(t *testing.T, db *Store, raw []byte) (image.Image, int, string) {
	t.Helper()
	form := url.Values{"photo": {base64.StdEncoding.EncodeToString(raw)}, "zoom": {"1"}, "offx": {"0.5"}, "offy": {"0.5"}}
	w := ask(db, "POST", "/profile/photo", form.Encode())
	if w.Code >= 400 {
		return nil, w.Code, w.Body.String()
	}
	img, err := jpeg.Decode(bytes.NewReader(db.photoBytes()))
	if err != nil {
		t.Fatal(err)
	}
	return img, w.Code, ""
}

func isColour(c color.Color, want color.RGBA) bool {
	r, g, b, _ := c.RGBA()
	return near(r, want.R) && near(g, want.G) && near(b, want.B)
}

// A phone stores the picture as the sensor saw it and says in the EXIF orientation how to turn
// it. The picture comes out turned, not lying on its side.
func TestPhotoHonoursExifOrientation(t *testing.T) {
	// stored 40 wide, 20 high, left red and right blue
	stored := jpegBytes(t, halves(40, 20))
	// topBottom: what the cropped picture shows at the top and at the bottom; otherwise at the
	// left and at the right
	for _, tc := range []struct {
		orient    uint16
		topBottom bool
		first     color.RGBA
		second    color.RGBA
	}{
		{6, true, red, blue},  // turned a quarter clockwise: the stored left half ends up on top
		{8, true, blue, red},  // turned a quarter the other way: it ends up at the bottom
		{3, false, blue, red}, // upside down: red and blue swap sides
		{2, false, blue, red}, // mirrored: the same
		{1, false, red, blue}, // as stored
	} {
		db := fixture(t)
		img, code, msg := uploadPhoto(t, db, withOrientation(t, stored, tc.orient))
		if img == nil {
			t.Fatalf("orientation %d: code %d: %s", tc.orient, code, msg)
		}
		a, b := img.At(150, 300), img.At(450, 300)
		if tc.topBottom {
			a, b = img.At(300, 150), img.At(300, 450)
		}
		if !isColour(a, tc.first) || !isColour(b, tc.second) {
			t.Errorf("orientation %d: got %v then %v, want %v then %v", tc.orient, a, b, tc.first, tc.second)
		}
	}
}

// A transparent picture comes out on white, not on the black a JPEG makes of nothing.
func TestTransparentPhotoGetsAWhiteBackground(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 60, 60))
	for y := 20; y < 40; y++ {
		for x := 20; x < 40; x++ {
			img.SetNRGBA(x, y, color.NRGBA{220, 30, 30, 255}) // an opaque square in the middle
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	stored, code, msg := uploadPhoto(t, fixture(t), b.Bytes())
	if stored == nil {
		t.Fatalf("code %d: %s", code, msg)
	}
	if c := stored.At(30, 30); !isColour(c, color.RGBA{255, 255, 255, 255}) {
		t.Errorf("the transparent corner is %v, want white", c)
	}
	if c := stored.At(300, 300); !isColour(c, red) {
		t.Errorf("the opaque middle is %v, want red", c)
	}
}

// A picture far bigger than the page needs is scaled down before anything else is done with it,
// and keeps its proportions.
func TestLargePhotoIsScaledDown(t *testing.T) {
	big := image.NewRGBA(image.Rect(0, 0, 3000, 2000))
	var b bytes.Buffer
	if err := png.Encode(&b, big); err != nil {
		t.Fatal(err)
	}
	out, err := normalizePhoto(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 1200 || cfg.Height != 800 {
		t.Errorf("3000x2000 became %dx%d, want 1200x800", cfg.Width, cfg.Height)
	}
	// one that is small enough and the right way up is left exactly as it is
	small := jpegBytes(t, halves(300, 200))
	if same, err := normalizePhoto(small); err != nil || !bytes.Equal(same, small) {
		t.Errorf("a small upright picture was changed (err %v)", err)
	}
}

// A picture with more pixels than the tab can decode is refused before it is read.
func TestHugePhotoIsRefused(t *testing.T) {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	raw := b.Bytes()
	// the header says 20000 by 20000; its checksum is made to match
	binary.BigEndian.PutUint32(raw[16:], 20000)
	binary.BigEndian.PutUint32(raw[20:], 20000)
	binary.BigEndian.PutUint32(raw[29:], crc32.ChecksumIEEE(raw[12:29]))
	if _, err := normalizePhoto(raw); err == nil || err.Error() != "This picture is too large. Use one under 64 megapixels." {
		t.Errorf("a 400 megapixel picture: %v", err)
	}
}

func TestWebPPhotoIsAccepted(t *testing.T) {
	raw, err := base64.StdEncoding.DecodeString(tinyWebP)
	if err != nil {
		t.Fatal(err)
	}
	stored, code, msg := uploadPhoto(t, fixture(t), raw)
	if stored == nil {
		t.Fatalf("code %d: %s", code, msg)
	}
	// lossy, so only "clearly red" can be asked of it
	if r, g, b, _ := stored.At(300, 300).RGBA(); r>>8 < 150 || g>>8 > 80 || b>>8 > 80 {
		t.Errorf("the WebP picture came out as rgb(%d,%d,%d), want red", r>>8, g>>8, b>>8)
	}
}

func TestUnknownPictureFormatSaysSo(t *testing.T) {
	for name, raw := range map[string][]byte{
		"bitmap":  append([]byte("BM"), make([]byte, 60)...),
		"text":    []byte("this is not a picture"),
		"too few": []byte{0xFF, 0xD8},
	} {
		_, code, msg := uploadPhoto(t, fixture(t), raw)
		if code != 400 || strings.TrimSpace(msg) != "This picture format is not supported. Use JPEG, PNG or WebP." {
			t.Errorf("%s: code %d, message %q", name, code, msg)
		}
	}
}

// A picture cut short, or one that only looks like a JPEG, is refused in one plain sentence. It
// used to come back as the decoder's own error text, or not at all for a small JPEG.
func TestBrokenPictureSaysItCouldNotBeRead(t *testing.T) {
	noise := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for i := range noise.Pix {
		noise.Pix[i] = byte(i * 7 % 251)
	}
	whole := jpegBytes(t, noise)
	scan := bytes.Index(whole, []byte{0xFF, 0xDA}) // the picture proper starts here
	var pngBuf bytes.Buffer
	png.Encode(&pngBuf, halves(64, 64))
	big := jpegBytes(t, halves(1500, 20)) // longer than the side a picture keeps, so it is decoded
	for name, raw := range map[string][]byte{
		"truncated jpeg":      whole[:(scan+len(whole))/2],
		"truncated big jpeg":  big[:len(big)-40],
		"truncated png":       pngBuf.Bytes()[:pngBuf.Len()/2],
		"jpeg without a scan": whole[:scan+20],
	} {
		_, code, msg := uploadPhoto(t, fixture(t), raw)
		if code != 400 || strings.TrimSpace(msg) != "This picture could not be read." {
			t.Errorf("%s: code %d, message %q", name, code, msg)
		}
	}
}
