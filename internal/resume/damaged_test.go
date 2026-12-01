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

	"offgridresume/internal/web"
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

// claimSize rewrites the frame size in the header of a baseline JPEG, so it claims a picture of
// w by h pixels while its data stays what it was.
func claimSize(t *testing.T, src []byte, w, h int) []byte {
	t.Helper()
	b := bytes.Clone(src)
	for i := 2; i+9 < len(b) && b[i] == 0xFF; i += 2 + (int(b[i+2])<<8 | int(b[i+3])) {
		if b[i+1] == 0xC0 {
			b[i+5], b[i+6], b[i+7], b[i+8] = byte(h>>8), byte(h), byte(w>>8), byte(w)
			return b
		}
	}
	t.Fatal("no frame header")
	return nil
}

// A picture whose header claims more pixels than are worth decoding was never decoded, so a
// file could carry one that fails to draw, and the PDF carried a broken image. It is left out
// with the note, as a picture that cannot be read is.
func TestPictureThatClaimsTooManyPixelsIsLeftOut(t *testing.T) {
	good := placeholderPhoto()
	for name, size := range map[string][2]int{
		"60000 by 60000": {60000, 60000},
		"65535 by 1000":  {65535, 1000},
		"8000 by 5001":   {8000, 5001},
	} {
		t.Run(name, func(t *testing.T) {
			s, err := LoadExport(withPhoto(t, claimSize(t, good, size[0], size[1]), ""))
			if err != nil {
				t.Fatalf("refused: %v", err)
			}
			if s.Photo != "" || s.Note == "" {
				t.Fatalf("picture kept (%d bytes) or no note (%q)", len(s.Photo), s.Note)
			}
		})
	}
}

// A version's list of hidden own fields, edited by hand to hold an id no own field has, kept it,
// so the own field given that id later started hidden in that version. Such ids go on load.
func TestHiddenOwnFieldsThatDoNotExistAreDropped(t *testing.T) {
	doc := `{"format":4,"tables":{"extra_lines":[{"id":"1","value":"A","pos":"0","archived":"0"},
		{"id":"2","value":"B","pos":"1","archived":"0"}]},
		"resumes":[{"id":"1","job_title":"V1","hidden_own":"2,7,x,,9"}],"seq":{"extra_lines":3}}`
	s, err := LoadExport([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Resumes[0]["hidden_own"]; got != "2" {
		t.Fatalf("hidden own fields %q, want only the one that exists", got)
	}
	mux := Routes(s)
	for range 6 {
		r := web.NewRequest("POST", "/entries/extra_lines", "value=new")
		r.Header.Set("X-Requested-With", "resumePost")
		mux.ServeHTTP(web.NewResponse(), r)
	}
	if n := len(s.Tables["extra_lines"]); n != 8 {
		t.Fatalf("%d own fields, want 8", n)
	}
	if hidden := hiddenOwn(s, "1"); hidden["7"] || hidden["9"] || !hidden["2"] {
		t.Fatalf("new own fields start hidden in the version: %v", hidden)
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
