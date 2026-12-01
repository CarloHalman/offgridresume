package resume

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"testing"
)

// withPhoto is the example document with its picture replaced by raw, base64 encoded as the
// document stores it, or by b64 as given when raw is nil.
func withPhoto(t *testing.T, raw []byte, b64 string) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(demo(t).Dump(), &doc); err != nil {
		t.Fatal(err)
	}
	if raw != nil {
		b64 = base64.StdEncoding.EncodeToString(raw)
	}
	doc["photo"] = b64
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// A picture that is not a JPEG the PDF can carry stopped every render of the page, and the
// stored document stopped it again at every start. It is left out with a note, and the rest of
// the document loads and renders in every template.
func TestPictureThatCannotBeReadIsLeftOut(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(1, 1, color.RGBA{200, 10, 10, 255})
	var pngBytes, gifBytes bytes.Buffer
	if err := png.Encode(&pngBytes, img); err != nil {
		t.Fatal(err)
	}
	if err := gif.Encode(&gifBytes, img, nil); err != nil {
		t.Fatal(err)
	}
	good := placeholderPhoto()
	cases := map[string][]byte{
		"a PNG":                   withPhoto(t, pngBytes.Bytes(), ""),
		"a GIF":                   withPhoto(t, gifBytes.Bytes(), ""),
		"a JPEG header alone":     withPhoto(t, good[:200], ""),
		"a JPEG cut in half":      withPhoto(t, good[:len(good)/2], ""),
		"bytes that mean nothing": withPhoto(t, []byte("not a picture at all"), ""),
		"base64 that is broken":   withPhoto(t, nil, "%%% not base64 %%%"),
	}
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			s, err := LoadExport(doc)
			if err != nil {
				t.Fatalf("refused: %v", err)
			}
			if s.Photo != "" || s.Note == "" {
				t.Fatalf("picture kept (%d bytes) or no note (%q)", len(s.Photo), s.Note)
			}
			if s.Profile["full_name"] != demo(t).Profile["full_name"] || len(s.Tables["experiences"]) == 0 {
				t.Fatal("the rest of the document was not loaded")
			}
			for _, tmpl := range []string{"double", "single", "ats"} {
				s.Settings["default_template"] = tmpl
				if _, _, err := renderResume(s, ""); err != nil {
					t.Fatalf("%s: %v", tmpl, err)
				}
			}
		})
	}

	s, err := LoadExport(withPhoto(t, good, ""))
	if err != nil || s.Photo == "" || s.Note != "" {
		t.Fatalf("a good picture: err %v, kept %v, note %q", err, s.Photo != "", s.Note)
	}
}

// A row that is null rather than an object stopped the program on import. The file is refused,
// like any other file that is not an export.
func TestNullRowsAreRefused(t *testing.T) {
	for name, doc := range map[string]string{
		"a version":              `{"format":4,"tables":{},"resumes":[null]}`,
		"a version item":         `{"format":4,"tables":{},"resume_items":[null]}`,
		"a skill":                `{"format":4,"tables":{"skills":[null]}}`,
		"an own field, format 3": `{"format":3,"tables":{"extra_lines":[null]}}`,
		"a job, format 2":        `{"format":2,"tables":{"experiences":[null]}}`,
		"a version, format 1":    `{"format":1,"tables":{},"cvs":[null]}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := LoadExport([]byte(doc)); err == nil {
				t.Fatal("accepted")
			}
			if _, err := LoadStore([]byte(doc)); err == nil {
				t.Fatal("accepted as a stored document")
			}
		})
	}
	// a null profile is no row of a list: it reads as an empty one, as before
	if _, err := LoadExport([]byte(`{"format":4,"tables":{},"profile":null}`)); err != nil {
		t.Fatal(err)
	}
}
