package resume

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/go-pdf/fpdf"
)

// bigFixture reproduces the shape of the seeded persona that surfaced the 0.13.0 layout
// defects: six jobs and twelve skills, enough content that the main column genuinely needs
// more than one page. render_test.go's fixture is deliberately kept to one page
// (TestDrawOrderInvariant asserts PageCount()==1 on it), so a second, bigger fixture is
// needed to exercise what happens once a page break actually falls inside the double column
// template's main column.
func bigFixture(t *testing.T) *Store {
	t.Helper()
	return loadFixture(t, "bigfixture")
}

// renderBigRaw is renderBig without the flattening, for tests that need to know which page
// a piece of text landed on rather than just its position in the whole document.
func renderBigRaw(t *testing.T, db *Store, key string) (raw []byte, pageCount int) {
	t.Helper()
	data, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := Render(data, key)
	if err != nil {
		t.Fatal(err)
	}
	pdf.SetCompression(false)
	path := filepath.Join(t.TempDir(), "big.pdf")
	if err := pdf.OutputFileAndClose(path); err != nil {
		t.Fatal(err)
	}
	if pdf.PageCount() < 2 {
		t.Fatalf("fixture is meant to overflow to a second page, got %d", pdf.PageCount())
	}
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw, pdf.PageCount()
}

func renderBig(t *testing.T, db *Store, key string) []string {
	t.Helper()
	raw, _ := renderBigRaw(t, db, key)
	return extract(t, raw)
}

// pageStream matches exactly the content-stream object fpdf's putpages() writes for a page:
// a dict holding nothing but /Length, immediately followed by "stream" ... "endstream". Every
// other stream object in the file carries extra dictionary keys — /Type /EmbeddedFile for the
// attached resume.json, /Type /XObject /Filter /DCTDecode for the photo — so this pattern
// picks out page content and nothing else, and putpages() writes those objects in page order
// (n := 1 to nb), so the Nth match here is page N. Checked against a real render with
// TestZZ-style probing before being relied on; if fpdf's output shape ever changes, the
// count check in extractPerPage below is what catches it, not a silent mismatch.
var pageStream = regexp.MustCompile(`(?s)<</Length \d+>>\r?\nstream\r?\n(.*?)endstream`)

// extractPerPage is extract() split by page, for asserting the weaker, page-by-page draw
// order guarantee drawRail (render.go) now keeps instead of the retired document-wide one.
func extractPerPage(t *testing.T, raw []byte, pageCount int) [][]string {
	t.Helper()
	matches := pageStream.FindAllSubmatch(raw, -1)
	if len(matches) != pageCount {
		t.Fatalf("found %d page content streams, want %d (pdf.PageCount()): fpdf's output "+
			"shape changed, or a page never made it into the file", len(matches), pageCount)
	}
	pages := make([][]string, len(matches))
	for i, m := range matches {
		pages[i] = extract(t, m[1])
	}
	return pages
}

// TestMainPrecedesRailPerPage replaces TestDrawOrderInvariantAcrossPages now that the rail
// is placed starting on page 1 regardless of whether the main column spills onto a second
// page. An empty grey panel on page 1 with the name, contact and every short list shoved onto
// page 2 is a worse defect than losing the document-wide version of that invariant.
// render.go's drawRail has the full reasoning; this pins down what is still guaranteed:
//
//   - Per page: on any page carrying both main-column and rail text, the main-column text
//     comes first in that page's own content stream.
//   - The main column's own draw order is unbroken: its landmarks come out in the order
//     they were stored, never scrambled by the rail landing between pages.
//   - The rail genuinely starts on page 1 — the direct regression check for the defect.
//
// `single` (render_single.go) is what to reach for when the single, document-wide reading
// order matters more than the rail's position on the page.
func TestMainPrecedesRailPerPage(t *testing.T) {
	db := bigFixture(t)
	raw, pageCount := renderBigRaw(t, db, "double")
	pages := extractPerPage(t, raw, pageCount)

	if indexOf(pages[0], "Contact") < 0 {
		t.Fatalf("the rail must start on page 1; found no %q there: %q", "Contact", pages[0])
	}

	mainLandmarks := []string{"Profile", "Financial Administrator", "Assistant Accountant",
		"Accounts Payable Clerk", "Driver", "Test Driver", "Driver Coach and Team Logistics",
		"Education"}
	railLandmarks := []string{"Contact", "Key skills and strengths", "SEPA payments",
		"Languages", "Activities and interests"}

	comparedAPage := false
	for pageNo, page := range pages {
		lastMain, firstRail := -1, -1
		for _, m := range mainLandmarks {
			if i := indexOf(page, m); i > lastMain {
				lastMain = i
			}
		}
		for _, r := range railLandmarks {
			if i := indexOf(page, r); i >= 0 && (firstRail < 0 || i < firstRail) {
				firstRail = i
			}
		}
		if lastMain < 0 || firstRail < 0 {
			continue
		}
		comparedAPage = true
		if firstRail < lastMain {
			t.Errorf("page %d: rail text (cell %d) precedes main-column text (cell %d): %q",
				pageNo+1, firstRail, lastMain, page)
		}
	}
	if !comparedAPage {
		t.Fatalf("no page carried both main-column and rail landmarks to compare: %q", pages)
	}

	// The main column's own order must survive regardless of how the rail now interleaves
	// between pages: this is what "unbroken across pages" actually means.
	flat := extract(t, raw)
	order := []string{"Profile", "Incident Commander", "Operations Chief",
		"Acting Incident Commander (temporary command)", "Detail Officer, later Detail Commander",
		"Cadet / Junior Officer", "Education", "Incident Command Qualification"}
	last := -1
	for _, s := range order {
		i := indexOf(flat, s)
		if i < 0 {
			t.Fatalf("missing main-column landmark %q in %q", s, flat)
		}
		if i <= last {
			t.Errorf("main column order broken: %q (cell %d) did not come after the "+
				"previous landmark (cell %d)", s, i, last)
		}
		last = i
	}
}

// TestATSIgnoresAccentAndPhoto pins the two promises the plain ATS template makes that no
// other template does: no decoration, and no photo EVER.
//
// The accent is checked by rendering the same rows twice with two different accents and
// comparing the page content streams byte for byte. That is the whole claim — not "the
// accent is muted" but "the accent changes nothing" — and it is the only check that cannot
// be satisfied by a colour that merely looks dark on screen. The photo is checked with
// show_photo ON: a template that draws no photo when asked not to proves nothing.
func TestATSIgnoresAccentAndPhoto(t *testing.T) {
	db := bigFixture(t)
	if err := setSetting(db, "show_photo", "1"); err != nil {
		t.Fatal(err)
	}
	data, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	if !data.ShowPhoto || len(data.Photo) == 0 {
		t.Fatal("the fixture must ask for a photo, or this test proves nothing")
	}

	streams := func(accent string) (string, []byte) {
		t.Helper()
		data.Accent = accent
		pdf, err := Render(data, "ats")
		if err != nil {
			t.Fatal(err)
		}
		pdf.SetCompression(false)
		path := filepath.Join(t.TempDir(), "ats.pdf")
		if err := pdf.OutputFileAndClose(path); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for _, m := range pageStream.FindAllSubmatch(raw, -1) {
			b.Write(m[1])
		}
		return b.String(), raw
	}

	blue, raw := streams("1f4e79")
	burgundy, _ := streams("6b2737")
	if blue != burgundy {
		t.Error("the plain ATS template must ignore the accent entirely: two accents drew " +
			"two different pages")
	}
	if bytes.Contains(raw, []byte("/Subtype /Image")) {
		t.Error("the plain ATS template must never embed a photo, even with show_photo on")
	}

	// The headings are the literal strings a keyword search matches, not the friendlier
	// wording the other two templates use (words.go:atsWord).
	cells := extract(t, raw)
	for _, want := range []string{"Summary", "Work experience", "Education",
		"Licences and certifications", "Skills"} {
		if indexOf(cells, want) < 0 {
			t.Errorf("missing the canonical heading %q: %q", want, cells)
		}
	}
	// Credentials before skills: a licence is a pass/fail filter, a skill only ranks. Every
	// template follows that order.
	if creds, skills := indexOf(cells, "Licences and certifications"), indexOf(cells, "Skills"); creds > skills {
		t.Errorf("licences and certifications (cell %d) must come before skills (cell %d)", creds, skills)
	}
	if i := indexOf(cells, "Key skills and strengths"); i >= 0 {
		t.Errorf("heading %d is the human template's wording, which matches no keyword search", i)
	}
}

// TestRailOverflowsPastMainColumn covers the other half of drawRail: a rail long enough to
// need more pages than the main column touched must continue onto a fresh page of its own,
// panel included, rather than being silently cut off once it runs out of existing pages to
// borrow from.
func TestRailOverflowsPastMainColumn(t *testing.T) {
	db := fixture(t) // one short job: the main column fits on page 1 alone.
	for i := range 40 {
		seed(t, db, "activities", "pos", strconv.Itoa(10+i), "title",
			fmt.Sprintf("Weekend activity number %d, described at enough length to hold its own line", i))
	}
	data, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := Render(data, "double")
	if err != nil {
		t.Fatal(err)
	}
	pdf.SetCompression(false)
	path := filepath.Join(t.TempDir(), "overflow.pdf")
	if err := pdf.OutputFileAndClose(path); err != nil {
		t.Fatal(err)
	}
	if pdf.PageCount() < 2 {
		t.Fatalf("an oversized rail alone must still push the document to a second page, got %d", pdf.PageCount())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pages := extractPerPage(t, raw, pdf.PageCount())

	if indexOf(pages[0], "Profile") < 0 {
		t.Errorf("the rail must still start on page 1: %q", pages[0])
	}
	last := pages[len(pages)-1]
	if indexLike(last, "Weekend activity number 39") < 0 {
		t.Errorf("the tail of the oversized rail must continue onto the last page: %q", last)
	}
	if c := strings.Count(strings.Join(flatten(pages), "\x1f"), "Document controller project management"); c > 1 {
		t.Errorf("the one-page main column must not repeat itself once the rail spills: got %d copies", c)
	}
}

func flatten(pages [][]string) []string {
	var out []string
	for _, p := range pages {
		out = append(out, p...)
	}
	return out
}

// TestSkillsSectionNotOrphaned guards the 0.13.0 fix for the "Key skills and strengths"
// heading landing at the foot of a page with two or three items, and the rest continuing on
// the next page with no heading at all. The heading must appear exactly once, and every
// skill must follow it with nothing from another section in between.
func TestSkillsSectionNotOrphaned(t *testing.T) {
	db := bigFixture(t)
	cells := renderBig(t, db, "double")

	heading := "Key skills and strengths"
	count := 0
	headingAt := -1
	for i, c := range cells {
		if c == heading {
			count++
			headingAt = i
		}
	}
	if count != 1 {
		t.Fatalf("expected exactly one %q heading, found %d in %q", heading, count, cells)
	}
	last := indexLike(cells, "decision-making under")
	if last < headingAt {
		t.Fatalf("last skill must come after its heading")
	}
	// every skill between the heading and the last one must actually be a skill, not a
	// stray rail marker leaking in because the section broke apart
	for _, c := range cells[headingAt+1 : last+1] {
		if c == "Profile" || c == "Contact" || c == "Languages" {
			t.Errorf("rail content %q appears inside the skills section", c)
		}
	}
}

// TestCertificatesListedNotRunOn guards the 0.13.0 fix for certificates rendering as one
// "Certificates: a · b · c" paragraph that wrapped mid-entry with the continuation hung at
// the label's width. Each certificate must now be its own cell, the way languages are.
func TestCertificatesListedNotRunOn(t *testing.T) {
	db := bigFixture(t)
	cells := renderBig(t, db, "double")

	// The year is right-aligned on the name's line since 0.14.4, so it extracts as its own
	// cell beside the name rather than inside the same parenthesised string.
	if indexOf(cells, "Incident Command Qualification") < 0 || indexOf(cells, "2027") < 0 {
		t.Errorf("certificate must extract as its own line with its year: %q", cells)
	}
	for _, c := range cells {
		if strings.Contains(c, "·") {
			t.Errorf("a cell still joins certificates with the run-on separator: %q", c)
		}
	}
}

// TestSingleColumnSkillsPreserveOrder guards the 0.13.0 fix that lays the `single`
// template's
// skills across three columns instead of one long list. Filling column by column (rather
// than row by row) is what keeps the extracted order the same as the stored order; this
// would fail if that filling order were ever flipped.
func TestSingleColumnSkillsPreserveOrder(t *testing.T) {
	db := bigFixture(t)
	cells := renderBig(t, db, "single")

	// The first line of each skill, in stored order. A skill too long for one column wraps
	// into a second cell, so the opening fragment is what identifies it; the order of those
	// fragments is the claim being tested.
	want := []string{"Large-scale incident command", "wildfire suppression planning",
		"heavy apparatus and aerial", "technical rescue instruction", "close personal protection",
		"crisis response under extreme", "base administration and",
		"small-crew and large-crew", "liaison with partner agencies",
		"remote and difficult-terrain", "discretion and confidentiality in",
		"ceremonial and protocol duties", "training and mentorship of",
		"decision-making under"}
	var got []string
	for _, c := range cells {
		for _, w := range want {
			if strings.HasPrefix(c, w) {
				got = append(got, w)
			}
		}
	}
	if len(got) != len(want) {
		t.Fatalf("expected %d skills in the text layer, found %d: %q", len(want), len(got), got)
	}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("skills changed order: position %d is %q, want %q (columns must fill "+
				"column by column, not row by row)", i, got[i], w)
		}
	}
}

// TestContactLineNeverExceedsRail guards a real defect: a long LinkedIn URL ran straight out
// of the rail and over the job title beside it. Shortening (contactLinks stripping the scheme,
// "www." and a trailing slash) is the first defence but not a guarantee — someone's URL will
// always be longer than the one you tested with — so this drives
// wrapContact, the fallback behind it, with a link far wider than either rail could ever
// hold and checks that nothing it hands back to railContact or sglContact is still too wide
// to fit.
func TestContactLineNeverExceedsRail(t *testing.T) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddPage()
	pdf.SetFont("Helvetica", "", 8.4)
	d := &doc{pdf: pdf, tr: pdf.UnicodeTranslatorFromDescriptor("")}

	resume := &ResumeData{
		LinkedIn:   "https://www.linkedin.com/in/a-person-5287a1b2c3d4e5f6g7h8i9j0k1l2m3n4o5",
		Website:    "https://www.example.com/a/very/deep/path/that/keeps-going-and-going-forever-and-ever",
		ExtraLines: []string{"GitHub: https://github.com/an-account/a-repository-with-an-extremely-long-name"},
	}
	links := contactLinks(resume)
	if len(links) == 0 {
		t.Fatal("fixture produced no contact lines to check")
	}

	// railW-2*railPad (the two column rail) is the narrow width a contact line is actually
	// drawn into; sglW and atsW are wide enough that only the most absurd fact could ever
	// trip them, which TestSingleColumnSkillsPreserveOrder's sibling coverage of render_single.go
	// leaves to this same check.
	for _, w := range []float64{railW - 2*railPad, sglW, atsW} {
		for _, c := range links {
			for _, line := range d.wrapContact(c.text, w) {
				if got := pdf.GetStringWidth(line); got > w+1e-9 {
					t.Errorf("wrapped contact line %q is %.2fmm wide, wider than the %.2fmm column it was wrapped for", line, got, w)
				}
			}
		}
	}
}

// TestCredentialsPinAboveExperience covers the flag a regulated sector needs: the licence and
// certificate block lifted above work experience for one application, and left where it is
// for the next. Asserted on all three templates, because the whole point of the flag is that
// it is a property of the resume rather than of the layout, and on the text layer rather than on
// coordinates, since that is the order a parser and a skim both take.
func TestCredentialsPinAboveExperience(t *testing.T) {
	db := bigFixture(t)
	seed(t, db, "licences", "name", "BIG registration", "issuer", "CIBG", "expires", "2031-01")
	data, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"double", "single", "ats"} {
		for _, pinned := range []bool{true, false} {
			data.PinTop = ""
			if pinned {
				data.PinTop = "licences"
			}
			pdf, err := Render(data, key)
			if err != nil {
				t.Fatal(err)
			}
			pdf.SetCompression(false)
			path := filepath.Join(t.TempDir(), "pin.pdf")
			if err := pdf.OutputFileAndClose(path); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			cells := extract(t, raw)
			creds := indexLike(cells, "Licences and certi")
			job := indexOf(cells, "Incident Commander")
			if creds < 0 || job < 0 {
				t.Fatalf("%s: need both the credential heading and a job title: %q", key, cells)
			}
			// every template also carries the block exactly once, whichever place it lands in
			seen := 0
			for _, c := range cells {
				if strings.HasPrefix(c, "Licences and certi") {
					seen++
				}
			}
			if seen != 1 {
				t.Errorf("%s pinned=%v: credential heading appears %d times, want once", key, pinned, seen)
			}
			if pinned && creds > job {
				t.Errorf("%s: pinned credentials (cell %d) must come before the first job (cell %d)", key, creds, job)
			}
			if !pinned && creds < job {
				t.Errorf("%s: unpinned credentials (cell %d) must come after the work history (cell %d)", key, creds, job)
			}
		}
	}
}

// textY is the height from the page bottom, in points, of the first text run that is exactly s,
// or -1 when there is none.
func textY(raw []byte, s string) float64 {
	for _, m := range textAt.FindAllSubmatch(raw, -1) {
		if string(m[3]) == s {
			y, _ := strconv.ParseFloat(string(m[2]), 64)
			return y
		}
	}
	return -1
}

// With the photo off, the Contact heading in the side column sits level with the name line at
// the top of the main column: the baselines are the same. With the photo on, the photo fills
// the top of the side column and the heading starts below it, lower than the name.
func TestContactHeadingLevelWithNameWithoutPhoto(t *testing.T) {
	db := fixture(t)
	if err := setSetting(db, "show_photo", "0"); err != nil {
		t.Fatal(err)
	}
	raw, _ := renderFixture(t, db)
	contact, name := textY(raw, "Contact"), textY(raw, "Mara Elise Castellanos")
	if contact < 0 || name < 0 {
		t.Fatalf("not found: Contact at %.2f, name at %.2f", contact, name)
	}
	if d := contact - name; d < -0.5 || d > 0.5 {
		t.Errorf("Contact is at %.2fpt and the name at %.2fpt: they are not level", contact, name)
	}
	if err := setSetting(db, "show_photo", "1"); err != nil {
		t.Fatal(err)
	}
	raw, _ = renderFixture(t, db)
	if textY(raw, "Contact") >= textY(raw, "Mara Elise Castellanos") {
		t.Error("with a photo the Contact heading should sit below the photo, lower than the name")
	}
}

var uriTarget = regexp.MustCompile(`/URI \(([^)]*)\)`)

// An extra personal detail line that holds a web address is a link in the PDF, the way the
// LinkedIn line is, in every template. A line without one stays plain text.
func TestExtraLineWithWebAddressIsALink(t *testing.T) {
	render := func(data *ResumeData, key string) []byte {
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
		return raw
	}
	plainData, err := Load(fixture(t), "")
	if err != nil {
		t.Fatal(err)
	}

	db := fixture(t)
	seed(t, db, "extra_lines", "label", "GitHub", "value", "GitHub: https://github.com/maracastellanos")
	seed(t, db, "extra_lines", "value", "maracastellanos.example.net/portfolio")
	seed(t, db, "extra_lines", "label", "Blog", "value", "Blog: www.maracastellanos.example.org")
	seed(t, db, "extra_lines", "label", "Driving licence", "value", "Driving licence: B")
	seed(t, db, "extra_lines", "label", "Registration", "value", "Registration: No. 12.345")
	data, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	links := []string{
		"https://github.com/maracastellanos",
		"https://maracastellanos.example.net/portfolio",
		"https://www.maracastellanos.example.org",
	}
	for _, key := range []string{"double", "single", "ats"} {
		raw := render(data, key)
		for _, want := range links {
			if !bytes.Contains(raw, []byte("/URI ("+want+")")) {
				t.Errorf("%s: no link to %s", key, want)
			}
		}
		for _, plain := range []string{"Driving licence: B", "Registration: No. 12.345"} {
			if !bytes.Contains(raw, []byte("("+plain+")")) {
				t.Errorf("%s: %q is missing from the page", key, plain)
			}
		}
		// the two lines without a web address add no link of their own: a wrapped line repeats
		// its link, so the targets are compared, not the annotations
		known := map[string]bool{}
		for _, m := range uriTarget.FindAllSubmatch(render(plainData, key), -1) {
			known[string(m[1])] = true
		}
		for _, m := range uriTarget.FindAllSubmatch(raw, -1) {
			if target := string(m[1]); !known[target] && !slices.Contains(links, target) {
				t.Errorf("%s: unexpected link to %s", key, target)
			}
		}
	}
}

// TestSingleColumnLanguagesInThreeColumns: the single column template lays languages out like
// skills, three columns filled column by column. Seven languages make rows of three, three and
// one. Each item must still reach the text layer whole and in the stored order, because a
// parser reads the stream and not the page.
func TestSingleColumnLanguagesInThreeColumns(t *testing.T) {
	db := bigFixture(t)
	for i, l := range [][2]string{{"Italian", "Basic"}, {"Latin", "Reading"}, {"Dutch", "A2"}} {
		seed(t, db, "languages", "name", l[0], "level", l[1], "pos", strconv.Itoa(4+i))
	}
	raw, _ := renderBigRaw(t, db, "single")
	cells := extract(t, raw)

	want := []string{"English (Native)", "Spanish (Fluent)", "French (Working knowledge)",
		"German (Conversational)", "Italian (Basic)", "Latin (Reading)", "Dutch (A2)"}
	last := -1
	for _, w := range want {
		i := indexOf(cells, w)
		if i < 0 {
			t.Fatalf("language %q is not one whole cell in the text layer: %q", w, cells)
		}
		if i < last {
			t.Errorf("language %q is out of order in the text layer", w)
		}
		last = i
	}

	x := make([]float64, len(want))
	for i, w := range want {
		// the content stream escapes parentheses
		x[i] = textX(raw, strings.NewReplacer("(", `\(`, ")", `\)`).Replace(w))
	}
	// Column by column: items 0 to 2 share a column, 3 to 5 the next, item 6 starts the third.
	for _, c := range [][]int{{0, 1, 2}, {3, 4, 5}} {
		for _, i := range c[1:] {
			if x[i] != x[c[0]] {
				t.Errorf("%q starts at x=%.1f, not in the column of %q at x=%.1f", want[i], x[i], want[c[0]], x[c[0]])
			}
		}
	}
	if !(x[0] < x[3] && x[3] < x[6]) {
		t.Errorf("languages are not three columns left to right: x = %.1f, %.1f, %.1f", x[0], x[3], x[6])
	}
	if step := x[3] - x[0]; step < sglW/3-1 || step > sglW/3+1 {
		t.Errorf("language columns are %.1fmm apart, want a third of the text width, %.1fmm", step, sglW/3)
	}
}

// TestSingleColumnCredentialsInTwoColumns: licences and certificates print in two columns in
// the single column template, licences first, filled column by column. An item too long for half
// the width wraps inside its column, and the year stays beside its first line.
func TestSingleColumnCredentialsInTwoColumns(t *testing.T) {
	db := bigFixture(t)
	raw, _ := renderBigRaw(t, db, "single")
	cells := extract(t, raw)

	// Two licences, then two certificates: rows of two, so the licences fill the left column.
	left := []string{"Executive Protection Commission", "Master Instructor"}
	right := []string{"Incident Command", "Heavy Apparatus and Aerial Operations"}
	last := -1
	for _, w := range append(append([]string{}, left...), right...) {
		i := indexOf(cells, w)
		if i < 0 {
			t.Fatalf("credential line %q is missing from the text layer: %q", w, cells)
		}
		if i < last {
			t.Errorf("credential line %q is out of order in the text layer", w)
		}
		last = i
	}
	// The issuer stays with its licence, on the line the name wraps onto.
	if i := indexOf(cells, "Master Instructor"); cells[i+1] != "2029" && cells[i+2] != "Certification, Fire Tactics" {
		t.Errorf("the licence's issuer and date are not beside its name: %q", cells[i:i+3])
	}
	xl, xr := textX(raw, left[0]), textX(raw, right[0])
	if x := textX(raw, left[1]); x != xl {
		t.Errorf("%q starts at x=%.1f, not in the left column at x=%.1f", left[1], x, xl)
	}
	if x := textX(raw, right[1]); x != xr {
		t.Errorf("%q starts at x=%.1f, not in the right column at x=%.1f", right[1], x, xr)
	}
	if step := xr - xl; step < sglW/2-1 || step > sglW/2+1 {
		t.Errorf("credential columns are %.1fmm apart, want half the text width, %.1fmm", step, sglW/2)
	}
}

// A credential too long for half the width wraps inside its column and does not run into the
// column beside it; the whole name still reassembles from the text layer.
func TestSingleColumnLongCredentialWrapsInItsColumn(t *testing.T) {
	db := fixture(t)
	const long = "Advanced Certificate in Structural Damage Assessment and Emergency Shoring Techniques"
	seed(t, db, "certificates", "name", long, "year", "2024")
	data, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := Render(data, "single")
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
	if indexOf(cells, long) >= 0 {
		t.Fatal("the whole name was drawn as one cell, so it did not wrap")
	}
	first := indexLike(cells, "Advanced Certificate in")
	if first < 0 {
		t.Fatalf("the start of the name is missing from the page: %q", cells)
	}
	var joined string
	for _, c := range cells[first:] {
		if c == "2024" {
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
}
