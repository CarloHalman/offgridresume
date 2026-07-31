package main

import (
	"bytes"

	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// seed inserts one row the way the SQL fixtures below used to, and fails the test the same
// way if a required field is missing. Every fixture in this file and in render_layout_test.go
// goes through it, so the rows are the rows the desktop program's tests used; only the
// statement that puts them there has changed, because there is no SQL to put them there with.
func seed(t *testing.T, db *Store, table string, kv ...string) string {
	t.Helper()
	row := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		row[kv[i]] = kv[i+1]
	}
	id, err := db.insert(table, row)
	if err != nil {
		t.Fatalf("seed %s: %v", table, err)
	}
	return id
}

// fixture is dummy content that exists only here; the real cv.db is never seeded with it.
func fixture(t *testing.T) *Store {
	t.Helper()
	db := NewStore()
	for k, v := range map[string]string{
		"full_name": "Daan de Jong",
		"headline":  "Document Controller · Information Management",
		"city":      "Amsterdam", "country": "Netherlands",
		"phone": "+31 6 12345678", "email": "daan@example.nl",
		"linkedin": "linkedin.com/in/daandejong",
	} {
		db.Profile[k] = v
	}
	seed(t, db, "descriptions", "label", "standard", "body",
		"Document controller with five years of experience in document control and digital archiving.")
	seed(t, db, "experiences", "role", "Document controller project management",
		"org", "Voorbeeld Infra B.V.", "place", "Rijswijk", "date_start", "2021-03",
		"is_current", "1", "pos", "0")
	seed(t, db, "experiences", "role", "Information management officer",
		"org", "Andere Organisatie", "place", "Amsterdam", "date_start", "2019-01",
		"date_end", "2021-02", "pos", "1")
	seed(t, db, "bullets", "experience_id", "1", "body", "Managed the DMS for 12 running projects.", "pos", "0")
	seed(t, db, "bullets", "experience_id", "1", "body", "Key user SharePoint and M365.", "pos", "1")
	seed(t, db, "bullets", "experience_id", "2", "body", "Digitised 40,000 files.", "pos", "0")
	seed(t, db, "education", "program", "Industrial Engineering and Management, BSc",
		"institution", "Hogeschool Voorbeeld", "date_start", "2026", "expected_end", "2030")
	seed(t, db, "certificates", "name", "Lean Six Sigma Yellow Belt", "year", "2024")
	for i, s := range []string{"SharePoint", "Relatics", "Power Query"} {
		seed(t, db, "skills", "name", s, "pos", strconv.Itoa(i))
	}
	seed(t, db, "languages", "name", "Dutch", "level", "native")
	seed(t, db, "languages", "name", "English", "level", "C1")
	seed(t, db, "activities", "title", "Sailing")
	return db
}

// extract returns the page text in CONTENT-STREAM ORDER, which is what `pdftotext -raw`
// and Apache PDFBox (so Tika, so most Java ATS pipelines) read. Done by scanning the
// uncompressed stream for text-showing operators rather than shelling out to poppler, so
// the test needs nothing installed and asserts the byte order in the file directly.
var showText = regexp.MustCompile(`\((?:[^()\\]|\\.)*\)\s*Tj`)

func extract(t *testing.T, data []byte) []string {
	t.Helper()
	var lines []string
	for _, m := range showText.FindAllString(string(data), -1) {
		s := m[1:strings.LastIndex(m, ")")]
		s = strings.NewReplacer(`\(`, "(", `\)`, ")", `\\`, `\`).Replace(s)
		lines = append(lines, s)
	}
	return lines
}

func renderFixture(t *testing.T, db *Store) ([]byte, []string) {
	t.Helper()
	data, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := Render(data, "double")
	if err != nil {
		t.Fatal(err)
	}
	pdf.SetCompression(false) // so the content stream is readable text
	path := filepath.Join(t.TempDir(), "out.pdf")
	if err := pdf.OutputFileAndClose(path); err != nil {
		t.Fatal(err)
	}
	if pdf.PageCount() != 1 {
		t.Fatalf("expected 1 page, got %d", pdf.PageCount())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw, extract(t, raw)
}

// indexLike finds a cell containing want. The text layer is cp1252, so a separator like ·
// is one byte there and comparing whole strings against UTF-8 source would never match.
func indexLike(cells []string, want string) int {
	for i, c := range cells {
		if strings.Contains(c, want) {
			return i
		}
	}
	return -1
}

func indexOf(cells []string, want string) int {
	for i, c := range cells {
		if c == want {
			return i
		}
	}
	return -1
}

// TestDrawOrderInvariant is the one test that must never be allowed to fail. Drawing the
// grey rail's text before the main column looks identical on screen but makes a
// stream-order extractor read the rail in the middle of the work history, splitting
// every job title from its dates. PLAN.md §3 has the measured evidence.
func TestDrawOrderInvariant(t *testing.T) {
	db := fixture(t)
	_, cells := renderFixture(t, db)

	role := indexOf(cells, "Document controller project management")
	dates := indexOf(cells, "Mar 2021 - present")
	if role < 0 || dates < 0 {
		t.Fatalf("first job title or its dates missing from the text layer: %q", cells)
	}
	// same line means adjacent cells: the title is drawn, then its dates, with nothing between
	if dates != role+1 {
		t.Errorf("job title and dates are %d cells apart, must be adjacent (same line): %q",
			dates-role, cells[role:min(dates+1, len(cells))])
	}

	// every main-column string must precede every rail string. Since 0.19.0 the rail carries
	// only contact, skills, languages and activities: the profile moved into the main column
	// (it is the block a 7-second skim is guaranteed to reach) and education, certificates
	// and licences were always there, because an ATS must be able to extract them.
	lastMain := max(indexLike(cells, "Lean Six Sigma"), indexOf(cells, "Education"))
	firstRail := indexOf(cells, "Contact")
	if lastMain < 0 || firstRail < 0 {
		t.Fatalf("expected both a main column and a rail: %q", cells)
	}
	if firstRail < lastMain {
		t.Errorf("rail is drawn before the end of the main column (rail at %d, main ends at %d): "+
			"this breaks stream-order extraction, see PLAN.md §3", firstRail, lastMain)
	}
}

// TestNameIsOneTextRun guards PLAN.md §3 Finding 3: drawing the name as a large initial
// plus a smaller remainder let Ghostscript reorder the cells into scrambled fragments. The
// name is no longer uppercased, but it must still leave the page as one run.
func TestNameIsOneTextRun(t *testing.T) {
	db := fixture(t)
	_, cells := renderFixture(t, db)
	if indexOf(cells, "Daan de Jong") < 0 {
		t.Errorf("name must extract as a single run %q, got %q", "Daan de Jong", cells[:min(4, len(cells))])
	}
}

// TestAddressIsCityOnly: a full street address is not expected on a CV and is more personal
// data than a first application needs. The columns are gone from the schema entirely now, so
// this asserts what remains: city and country, together, on the page and in the JSON copy.
func TestAddressIsCityOnly(t *testing.T) {
	db := fixture(t)
	_, cells := renderFixture(t, db)
	if indexLike(cells, "Amsterdam") < 0 {
		t.Errorf("the city should be on the CV: %q", cells)
	}
	for _, gone := range []string{"street", "postcode"} {
		if _, ok := db.Profile[gone]; ok {
			t.Errorf("the document still carries %q; data never collected cannot leak", gone)
		}
	}
}

// TestEmbeddedResume: the structured copy rides along and carries the same rows.
func TestEmbeddedResume(t *testing.T) {
	db := fixture(t)
	raw, _ := renderFixture(t, db)
	// the filename is stored UTF-16 and the content is Flate-compressed, so assert on the
	// object markers; `pdfdetach -list` is the human-readable confirmation
	if !strings.Contains(string(raw), "/EmbeddedFile") || !strings.Contains(string(raw), "/Filespec") {
		t.Fatal("no embedded file object in the PDF")
	}
	data, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	js := string(jsonResume(data))
	for _, want := range []string{`"name": "Daan de Jong"`,
		`"position": "Document controller project management"`,
		`"startDate": "2021-03"`, `"Lean Six Sigma Yellow Belt"`} {
		if !strings.Contains(js, want) {
			t.Errorf("resume.json is missing %s", want)
		}
	}
}

// TestPhotoToggleAndLicences: the photo is a yes/no per version rather than a property of
// the template, and a licence is its own section because a regulated sector screens for it
// before anything else. Both are asserted on the drawn file: the photo by whether an image
// object is embedded at all, the licence by its text extracting in reading order.
func TestPhotoToggleAndLicences(t *testing.T) {
	db := fixture(t)
	seed(t, db, "licences", "name", "VCA Basic", "issuer", "SSVV", "expires", "2030-06")
	for _, tc := range []struct {
		on   bool
		want bool
	}{{true, true}, {false, false}} {
		if err := setSetting(db, "show_photo", map[bool]string{true: "1", false: "0"}[tc.on]); err != nil {
			t.Fatal(err)
		}
		raw, cells := renderFixture(t, db)
		if got := bytes.Contains(raw, []byte("/Subtype /Image")); got != tc.want {
			t.Errorf("show_photo=%v: image embedded=%v, want %v", tc.on, got, tc.want)
		}
		// One merged section since 0.19.0, licences first, each drawn like a certificate:
		// the name in bold with the expiry right-aligned on the same line, so the two cells
		// are adjacent in the stream rather than the expiry hanging on a line of its own.
		name := indexOf(cells, "VCA Basic, SSVV")
		if indexOf(cells, "Licences and certificates") < 0 || name < 0 {
			t.Errorf("show_photo=%v: the licence section is missing from %q", tc.on, cells)
		} else if indexOf(cells, "until Jun 2030") != name+1 {
			t.Errorf("show_photo=%v: the expiry must sit on the licence's own line: %q", tc.on, cells)
		}
	}
}

// TestTickedItemsOnly: a CV renders exactly what is ticked for it, nothing else.
func TestTickedItemsOnly(t *testing.T) {
	db := fixture(t)
	cv := seed(t, db, "cvs", "job_title", "Document controller", "template", "double")
	db.addItem(resume, "experiences", "2")
	data, err := Load(db, cv)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Jobs) != 1 || data.Jobs[0].Org != "Andere Organisatie" {
		t.Fatalf("expected only the ticked experience, got %+v", data.Jobs)
	}
	if len(data.Jobs[0].Bullets) != 0 {
		t.Errorf("bullets must be ticked in their own right, got %q", data.Jobs[0].Bullets)
	}
}

// TestAccentPerVersion: the accent used to be one global setting, so switching it while
// reviewing one saved version bled into every other version and into the live pool preview.
// Each saved version now keeps its own, so two versions must render with two different ones.
func TestAccentPerVersion(t *testing.T) {
	db := fixture(t)
	one := seed(t, db, "cvs", "job_title", "Blue version", "template", "double", "accent", "1f4e79")
	two := seed(t, db, "cvs", "job_title", "Slate version", "template", "double", "accent", "2f4f4f")
	blue, err := Load(db, one)
	if err != nil {
		t.Fatal(err)
	}
	slate, err := Load(db, two)
	if err != nil {
		t.Fatal(err)
	}
	if blue.Accent != "1f4e79" || slate.Accent != "2f4f4f" {
		t.Fatalf("got %q and %q, want each version to keep the accent it was saved with", blue.Accent, slate.Accent)
	}
}

// TestNoPersonalDataInBinary guards the release: nothing about any individual may be
// compiled in. The templates and the CSS are the only embedded assets and they are generic.
// The fixture data now travels as demo.json, a file served beside the WASM rather than baked
// into it, which is what this checks has not quietly changed.
func TestNoPersonalDataInBinary(t *testing.T) {
	embedded, err := assets.ReadFile("templates/app.html")
	if err != nil {
		t.Fatal(err)
	}
	layout, err := assets.ReadFile("templates/layout.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"Daan", "de Jong", "Milan", "de Ridder", "example.nl",
		"Straatnaam", "Amsterdam", "Eindhoven"} {
		if strings.Contains(string(embedded), s) || strings.Contains(string(layout), s) {
			t.Errorf("an embedded template contains personal-looking data: %q", s)
		}
	}
}

// TestCropMatchesTheFramer pins the maths the picture framer and the server share. The
// preview in the browser positions the image with the same side/offset formula; if this
// drifts, what you frame stops being what you get and nobody notices until a CV goes out
// with a badly cropped face.
func TestCropMatchesTheFramer(t *testing.T) {
	// four quadrants, each a flat colour, so a crop can be identified by its centre pixel
	const n = 400
	src := image.NewRGBA(image.Rect(0, 0, n, n))
	want := map[string]color.RGBA{
		"topleft":     {220, 40, 40, 255},
		"topright":    {40, 220, 40, 255},
		"bottomleft":  {40, 40, 220, 255},
		"bottomright": {220, 220, 40, 255},
	}
	for y := range n {
		for x := range n {
			switch {
			case x < n/2 && y < n/2:
				src.Set(x, y, want["topleft"])
			case y < n/2:
				src.Set(x, y, want["topright"])
			case x < n/2:
				src.Set(x, y, want["bottomleft"])
			default:
				src.Set(x, y, want["bottomright"])
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}

	// zoom 2 takes a quadrant; the two offsets choose which one
	for _, tc := range []struct {
		name string
		crop Crop
	}{
		{"topleft", Crop{OffX: 0, OffY: 0, Zoom: 2}},
		{"topright", Crop{OffX: 1, OffY: 0, Zoom: 2}},
		{"bottomleft", Crop{OffX: 0, OffY: 1, Zoom: 2}},
		{"bottomright", Crop{OffX: 1, OffY: 1, Zoom: 2}},
	} {
		out, err := preparePhoto(buf.Bytes(), tc.crop, 100)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		img, err := jpeg.Decode(bytes.NewReader(out))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if b := img.Bounds(); b.Dx() != 100 || b.Dy() != 100 {
			t.Errorf("%s: expected a 100x100 square, got %dx%d", tc.name, b.Dx(), b.Dy())
		}
		r, g, bl, _ := img.At(50, 50).RGBA()
		exp := want[tc.name]
		if near(r, exp.R) && near(g, exp.G) && near(bl, exp.B) {
			continue
		}
		t.Errorf("%s: crop landed on the wrong quadrant, centre is rgb(%d,%d,%d), expected rgb(%d,%d,%d)",
			tc.name, r>>8, g>>8, bl>>8, exp.R, exp.G, exp.B)
	}

	// out of range values must be clamped, not produce a broken image
	if _, err := preparePhoto(buf.Bytes(), Crop{OffX: -5, OffY: 9, Zoom: 0}, 50); err != nil {
		t.Errorf("out-of-range crop should clamp, got %v", err)
	}
}

// near allows for JPEG being lossy: quadrant colours are far apart, so a wide band is fine.
func near(got uint32, want uint8) bool {
	d := int(got>>8) - int(want)
	return d > -28 && d < 28
}

// TestOldDatabaseComesForward covers the two ways a document written by an older version can
// point at something this one no longer has, both of which were live in the owner's own cv.db:
//
//   - A template key the binary dropped. This one is loud: the version does not fall back to
//     anything, it fails to render at all.
//   - An accent retired at 0.18.0 (brown, deep red, indigo). This one is quiet, which is why
//     it survived: the hex still parses and still prints, but no swatch in the picker matches
//     it, so the row of colours comes up with none of them marked and no way to tell what the
//     page is using. cv.db was on 3d3d6b with a saved version on 7b2d26 when this was found.
//
// The document is built exactly as an old export would be found, then asked to come out the
// other side of LoadStore on something the application can both draw and show. Reading the
// file is what triggers it here, where opening the database was what triggered it before.
func TestOldDatabaseComesForward(t *testing.T) {
	db := fixture(t)
	seed(t, db, "cvs", "job_title", "From sidebar", "template", "sidebar", "accent", "7b2d26")
	seed(t, db, "cvs", "job_title", "From split", "template", "split", "accent", "6b2737")
	seed(t, db, "cvs", "job_title", "From column", "template", "column", "accent", defaultAccent)
	db.Settings["default_template"] = "split"
	db.Settings["accent"] = "3d3d6b"

	db, err := LoadStore(db.Dump())
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"1": "double", "2": "double", "3": "single"} {
		got := db.row("cvs", id)["template"]
		if got != want {
			t.Errorf("cv %s: template %q, want %q", id, got, want)
		}
		data, err := Load(db, id)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Render(data, got); err != nil {
			t.Errorf("cv %s does not render on %q: %v", id, got, err)
		}
	}
	if got := getSetting(db, "default_template"); got != "double" {
		t.Errorf("default_template is %q, want %q", got, "double")
	}

	// the retired accents, global and per version
	if got := getSetting(db, "accent"); got != defaultAccent {
		t.Errorf("a retired global accent stayed %q, want the default %q", got, defaultAccent)
	}
	if acc := db.row("cvs", "1")["accent"]; !knownAccent(acc) {
		t.Errorf("cv 1 kept accent %q, which no swatch in the picker can show", acc)
	}
	// and a colour still in the palette must not be touched
	if acc := db.row("cvs", "2")["accent"]; acc != "6b2737" {
		t.Errorf("a current accent was overwritten: got %q", acc)
	}
}
