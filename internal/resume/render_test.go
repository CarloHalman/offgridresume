package resume

import (
	"bytes"

	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The two fixtures are storage documents under testdata/. Both are invented content written
// for these tests: no real person's data goes anywhere near them.
//
//	go run ./tools/dumpdb bigfixture > testdata/bigfixture.json
//
// That matters more than it looks: retyping a fixture by hand into Go is a silent
// transcription error in the one place a test suite cannot afford one, because every
// assertion below is measured against these exact rows.
func loadFixture(t *testing.T, name string) *Store {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	db, err := LoadStore(raw)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

// seed adds one row to a fixture, for the tests that need something the fixture does not have.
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

// fixture is invented content that exists only here.
func fixture(t *testing.T) *Store {
	t.Helper()
	return loadFixture(t, "fixture")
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
// every job title from its dates.
func TestDrawOrderInvariant(t *testing.T) {
	db := fixture(t)
	_, cells := renderFixture(t, db)

	role := indexOf(cells, "Freelance Photographer")
	dates := indexOf(cells, "Sep 2016 - present")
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
			"this breaks stream-order extraction", firstRail, lastMain)
	}
}

// TestNameIsOneTextRun guards the name being drawn in a single call: a large initial plus a
// smaller remainder let Ghostscript reorder the cells into two unusable fragments. The name is
// no longer uppercased, but it must still leave the page as one run.
func TestNameIsOneTextRun(t *testing.T) {
	db := fixture(t)
	_, cells := renderFixture(t, db)
	if indexOf(cells, "Mara Elise Castellanos") < 0 {
		t.Errorf("name must extract as a single run %q, got %q", "Mara Elise Castellanos", cells[:min(4, len(cells))])
	}
}

// TestAddressIsCityOnly: a full street address is not expected on a resume and is more personal
// data than a first application needs. The columns are gone from the schema entirely now, so
// this asserts what remains: city and country, together, on the page and in the JSON copy.
func TestAddressIsCityOnly(t *testing.T) {
	db := fixture(t)
	_, cells := renderFixture(t, db)
	if indexLike(cells, "Portland") < 0 {
		t.Errorf("the city should be on the resume: %q", cells)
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
	for _, want := range []string{`"name": "Mara Elise Castellanos"`,
		`"position": "Freelance Photographer"`,
		`"startDate": "2016-09"`, `"Regional Press Photographer Credential"`} {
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

// TestTickedItemsOnly: a resume renders exactly what is ticked for it, nothing else.
func TestTickedItemsOnly(t *testing.T) {
	db := fixture(t)
	resume := seed(t, db, "resumes", "job_title", "Document controller", "template", "double")
	db.addItem(resume, "experiences", "2")
	data, err := Load(db, resume)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Jobs) != 1 || data.Jobs[0].Org != "Cascade Ridge Rescue Team" {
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
	one := seed(t, db, "resumes", "job_title", "Blue version", "template", "double", "accent", "1f4e79")
	two := seed(t, db, "resumes", "job_title", "Slate version", "template", "double", "accent", "2f4f4f")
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
	embedded, err := assets.ReadFile("templates/app.gohtml")
	if err != nil {
		t.Fatal(err)
	}
	layout, err := assets.ReadFile("templates/layout.gohtml")
	if err != nil {
		t.Fatal(err)
	}
	// The fixture characters, because a template is a shape and never a person: any of these
	// appearing in one means somebody pasted data where the shape belongs. Naming the invented
	// characters rather than a real person's details keeps the guard honest without carrying
	// the very strings it exists to keep out.
	for _, s := range []string{"Mara", "Castellanos", "Tobias", "Reinholt",
		"Portland", "Harbor Courier", "Northwind Labs", "example.com"} {
		if strings.Contains(string(embedded), s) || strings.Contains(string(layout), s) {
			t.Errorf("an embedded template contains personal-looking data: %q", s)
		}
	}
}

// TestCropMatchesTheFramer pins the maths the picture framer and the server share. The
// preview in the browser positions the image with the same side/offset formula; if this
// drifts, what you frame stops being what you get and nobody notices until a resume goes out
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
// point at something this one no longer has:
//
//   - A template key the binary dropped. This one is loud: the version does not fall back to
//     anything, it fails to render at all.
//   - An accent retired at 0.18.0 (brown, deep red, indigo). This one is quiet, which is why
//     it survived: the hex still parses and still prints, but no swatch in the picker matches
//     it, so the row of colours comes up with none of them marked and no way to tell what the
//     page is using.
//
// The document is built exactly as an old export would be found, then asked to come out the
// other side of LoadStore on something the application can both draw and show.
func TestOldDatabaseComesForward(t *testing.T) {
	db := fixture(t)
	// The ids are captured rather than assumed: the fixture carries saved versions of its own,
	// so these do not start at 1 and would move again the next time the fixture grows.
	sidebar := seed(t, db, "resumes", "job_title", "From sidebar", "template", "sidebar", "accent", "7b2d26")
	split := seed(t, db, "resumes", "job_title", "From split", "template", "split", "accent", "6b2737")
	column := seed(t, db, "resumes", "job_title", "From column", "template", "column", "accent", defaultAccent)
	db.Settings["default_template"] = "split"
	db.Settings["accent"] = "3d3d6b"

	db, err := LoadStore(db.Dump())
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{sidebar: "double", split: "double", column: "single"} {
		got := db.row("resumes", id)["template"]
		if got != want {
			t.Errorf("resume %s: template %q, want %q", id, got, want)
		}
		data, err := Load(db, id)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Render(data, got); err != nil {
			t.Errorf("resume %s does not render on %q: %v", id, got, err)
		}
	}
	if got := getSetting(db, "default_template"); got != "double" {
		t.Errorf("default_template is %q, want %q", got, "double")
	}

	// the retired accents, global and per version
	if got := getSetting(db, "accent"); got != defaultAccent {
		t.Errorf("a retired global accent stayed %q, want the default %q", got, defaultAccent)
	}
	if acc := db.row("resumes", sidebar)["accent"]; !knownAccent(acc) {
		t.Errorf("the retired accent stayed %q, which no swatch in the picker can show", acc)
	}
	// and a colour still in the palette must not be touched
	if acc := db.row("resumes", split)["accent"]; acc != "6b2737" {
		t.Errorf("a current accent was overwritten: got %q", acc)
	}
}

// TestLongCredentialWraps: a certificate or licence with a long name used to be drawn in a cell
// that does not wrap, so it printed through the year beside it and off the right margin, where
// it was clipped mid-word. It wraps now, and it wraps inside the width the year does not use, so
// the second line starts under the first rather than beside a number.
func TestLongCredentialWraps(t *testing.T) {
	db := fixture(t)
	const long = "Advanced Certificate in Structural Damage Assessment and Emergency Shoring Techniques"
	seed(t, db, "certificates", "name", long, "year", "2024")
	data, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := Render(data, "double")
	if err != nil {
		t.Fatal(err)
	}
	pdf.SetCompression(false)
	path := filepath.Join(t.TempDir(), "out.pdf")
	if err := pdf.OutputFileAndClose(path); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cells := extract(t, raw)

	// wrapped means the name arrives as more than one cell, none of them the whole string
	if indexOf(cells, long) >= 0 {
		t.Fatal("the whole name was drawn as one cell, so it did not wrap and runs off the page")
	}
	first := indexLike(cells, "Advanced Certificate in Structural")
	if first < 0 {
		t.Fatalf("the start of the name is missing from the page: %q", cells)
	}
	// Every piece of it still reaches the text layer, in order. The year is drawn between the
	// first line and the second, because it belongs beside the first, so it is skipped while
	// the name is put back together rather than treated as part of it.
	var joined string
	sawYear := false
	for _, c := range cells[first:] {
		if c == "2024" {
			sawYear = true
			continue
		}
		joined += c + " "
		if strings.Contains(joined, "Shoring Techniques") {
			break
		}
	}
	if !strings.Contains(strings.Join(strings.Fields(joined), " "), long) {
		t.Errorf("the wrapped lines do not reassemble into the name: %q", joined)
	}
	if !sawYear {
		t.Error("the year went missing when the name wrapped")
	}
}
