package resume

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-pdf/fpdf"
)

// The CV language, the format 3 fields on the page, and the section order. render_test.go and
// render_layout_test.go hold the older contract; these tests add to it.

// renderData draws loaded data with one template and returns the file and its text cells.
func renderData(t *testing.T, data *ResumeData, key string) ([]byte, []string) {
	t.Helper()
	pdf, err := Render(data, key)
	if err != nil {
		t.Fatal(err)
	}
	pdf.SetCompression(false)
	path := filepath.Join(t.TempDir(), key+".pdf")
	if err := pdf.OutputFileAndClose(path); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw, extract(t, raw)
}

// renderStore loads the whole pool of a store and draws it.
func renderStore(t *testing.T, db *Store, key string) ([]byte, []string) {
	t.Helper()
	data, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	return renderData(t, data, key)
}

// latin1 is a string as the text layer holds it: the page font is Windows-1252, one byte per
// letter, so "·" or "é" in Go source must be converted before comparing against a cell.
func latin1(s string) string {
	pdf := fpdf.New("P", "mm", "A4", "")
	return pdf.UnicodeTranslatorFromDescriptor("")(s)
}

// An empty document prints no heading at all, and no photo: issue 24's empty Contact heading
// came from a blank place line, and the grey silhouette from a stand-in picture.
func TestEmptyDocumentHasNoHeading(t *testing.T) {
	db := NewStore()
	if db.Settings["show_photo"] != "1" {
		t.Fatal("a new document must ask for a photo, or this test proves nothing")
	}
	var heads []string
	for _, k := range []string{"work", "education", "skills", "profile", "contact",
		"languages", "activities", "credentials"} {
		heads = append(heads, word(k), atsWord(k))
	}
	for _, key := range []string{"double", "single", "ats"} {
		raw, cells := renderStore(t, db, key)
		for _, c := range cells {
			for _, h := range heads {
				if c == h {
					t.Errorf("%s: the heading %q printed over nothing", key, c)
				}
			}
		}
		if bytes.Contains(raw, []byte("/Subtype /Image")) {
			t.Errorf("%s: a photo printed although none was uploaded", key)
		}
	}
}
