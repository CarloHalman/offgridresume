package resume

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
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
	for _, l := range wordLists {
		for _, k := range []string{"work", "education", "skills", "profile", "contact",
			"languages", "activities", "credentials"} {
			heads = append(heads, latin1(foldLatin(l.words[k])))
		}
		for _, v := range l.ats {
			heads = append(heads, v)
		}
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

// Every language carries every fixed word and twelve months.
func TestEveryLanguageHasEveryWord(t *testing.T) {
	for _, l := range cvLanguages {
		list, ok := wordLists[l]
		if !ok {
			t.Errorf("no word list for %q", l)
			continue
		}
		for key := range wordLists["en"].words {
			if list.words[key] == "" {
				t.Errorf("%s: no word for %q", l, key)
			}
		}
		for i, m := range list.months {
			if m == "" {
				t.Errorf("%s: month %d is empty", l, i+1)
			}
		}
	}
}

// widestDates is the date text of the given kind that takes the most room in a language, and
// the stored values that produce it.
func widestDates(pdf *fpdf.Fpdf, tr func(string) string, lang string) (text, start, end string, current bool) {
	best := -1.0
	for a := 1; a <= 12; a++ {
		for b := 0; b <= 12; b++ { // b 0 is a current entry
			s, e := "2024-"+twoDigits(a), ""
			if b > 0 {
				e = "2025-" + twoDigits(b)
			}
			txt := dateRange(lang, s, e, b == 0)
			if w := pdf.GetStringWidth(tr(foldLatin(txt))); w > best {
				best, text, start, end, current = w, txt, s, e, b == 0
			}
		}
	}
	return
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// textX is where a cell holding s starts, in mm, read from the uncompressed content stream.
var textAt = regexp.MustCompile(`BT ([\d.]+) ([\d.]+) Td \(((?:[^()\\]|\\.)*)\)\s*Tj ET`)

func textX(raw []byte, s string) float64 {
	for _, m := range textAt.FindAllSubmatch(raw, -1) {
		if string(m[3]) == s {
			x, _ := strconv.ParseFloat(string(m[1]), 64)
			return x * 25.4 / 72
		}
	}
	return -1
}

// The widest date pair of every language, and the widest licence expiry, fit the 32mm date
// column: measured with the page font, and found inside the column on a rendered page.
func TestDateColumnFitsEveryLanguage(t *testing.T) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddPage()
	pdf.SetFont("Helvetica", "", 8.8)
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	room := 32 - pdf.GetCellMargin()
	for _, lang := range cvLanguages {
		text, start, end, current := widestDates(pdf, tr, lang)
		if w := pdf.GetStringWidth(tr(foldLatin(text))); w > room {
			t.Errorf("%s: %q is %.2fmm wide, the date column holds %.2fmm", lang, text, w, room)
		}
		until, expires := "", ""
		for m := 1; m <= 12; m++ {
			e := "2030-" + twoDigits(m)
			u := word(lang, "until") + " " + fmtDate(lang, e)
			if pdf.GetStringWidth(tr(foldLatin(u))) > pdf.GetStringWidth(tr(foldLatin(until))) {
				until, expires = u, e
			}
		}
		if w := pdf.GetStringWidth(tr(foldLatin(until))); w > room {
			t.Errorf("%s: %q is %.2fmm wide, the date column holds %.2fmm", lang, until, w, room)
		}

		db := NewStore()
		db.Settings["lang"] = lang
		seed(t, db, "experiences", "role", "Role", "org", "Org", "date_start", start,
			"date_end", end, "is_current", boolStr(current))
		seed(t, db, "licences", "name", "Licence", "expires", expires)
		for key, col := range map[string]float64{
			"double": railW + railPad + (210 - railW - railPad - mR) - 32,
			"single": sglX + sglW - 32,
		} {
			raw, _ := renderStore(t, db, key)
			for _, s := range []string{text, until} {
				x := textX(raw, tr(foldLatin(s)))
				if x < 0 {
					t.Fatalf("%s %s: %q not on the page", lang, key, s)
				}
				want := col
				if s == until && key == "single" {
					// The single column template prints credentials in two columns, so a
					// lone licence sits in the left one and its date column ends with it.
					want = sglX + sglW/float64(sglCertCols) - sglColGap - 32
				}
				if x < want {
					t.Errorf("%s %s: %q starts at %.2fmm, left of the date column at %.2fmm",
						lang, key, s, x, want)
				}
			}
		}
	}
}

// A date stored as a bare year prints as the year.
func TestYearOnlyDates(t *testing.T) {
	if got := fmtDate("nl", "2019"); got != "2019" {
		t.Errorf("fmtDate(2019) = %q", got)
	}
	db := NewStore()
	seed(t, db, "experiences", "role", "Fitter", "org", "Acme", "date_start", "2019",
		"date_end", "2021", "is_current", "0")
	seed(t, db, "experiences", "role", "Welder", "org", "Acme", "date_start", "2022",
		"is_current", "1")
	seed(t, db, "education", "program", "Mechatronics", "institution", "ROC", "date_start", "2015",
		"date_end", "2018")
	for _, key := range []string{"double", "single", "ats"} {
		_, cells := renderStore(t, db, key)
		for _, want := range []string{"2019 - 2021", "2022 - present", "2015 - 2018"} {
			if indexOf(cells, want) < 0 {
				t.Errorf("%s: %q missing from %q", key, want, cells)
			}
		}
	}
}

// A CV in another language prints its dates and date words in it, and the PDF says which
// language it is in.
func TestDutchCVPrintsDutchWords(t *testing.T) {
	db := NewStore()
	db.Settings["lang"] = "nl"
	seed(t, db, "experiences", "role", "Monteur", "org", "Acme", "date_start", "2024-03",
		"is_current", "1")
	seed(t, db, "licences", "name", "Rijbewijs B", "expires", "2033-05")
	raw, cells := renderStore(t, db, "double")
	for _, want := range []string{"mrt 2024 - heden", "geldig tot mei 2033", "Werkervaring"} {
		if indexOf(cells, want) < 0 {
			t.Errorf("%q missing from %q", want, cells)
		}
	}
	if !bytes.Contains(raw, []byte("/Lang (nl)")) {
		t.Error("the Dutch CV does not carry /Lang (nl)")
	}
}

// A job prints its text, its bullets, or both, and a study prints the same way.
func TestJobAndStudyTextAndBullets(t *testing.T) {
	db := NewStore()
	seed(t, db, "experiences", "role", "Text only", "org", "A", "date_start", "2022-01",
		"body", "Ran the night shift.")
	both := seed(t, db, "experiences", "role", "Both", "org", "B", "date_start", "2021-01",
		"body", "Kept the line running.")
	seed(t, db, "bullets", "experience_id", both, "body", "Fitted the new press.")
	bullets := seed(t, db, "experiences", "role", "Bullets only", "org", "C", "date_start", "2020-01")
	seed(t, db, "bullets", "experience_id", bullets, "body", "Sorted returns.")
	old := seed(t, db, "education", "program", "Older study", "institution", "X",
		"date_start", "2015-09", "date_end", "2018-06")
	study := seed(t, db, "education", "program", "Newer study", "institution", "Y",
		"date_start", "2019-09", "date_end", "2023-06", "body", "Projects and subjects.")
	seed(t, db, "bullets", "education_id", study, "body", "Built a sorting robot.")
	_ = old

	for _, key := range []string{"double", "single", "ats"} {
		_, cells := renderStore(t, db, key)
		inOrder := []string{"Text only", "Ran the night shift.", "Both", "Kept the line running.",
			"Fitted the new press.", "Bullets only", "Sorted returns.",
			"Newer study", "Projects and subjects.", "Built a sorting robot.", "Older study"}
		last := -1
		for _, s := range inOrder {
			i := indexOf(cells, s)
			if i < 0 {
				t.Fatalf("%s: %q missing from %q", key, s, cells)
			}
			if i < last {
				t.Errorf("%s: %q is out of order: %q", key, s, cells)
			}
			last = i
		}
	}
}

// A custom order moves sections within their column, and the main column still comes before
// the rail on every page.
func TestMainBeforeRailWithCustomOrder(t *testing.T) {
	db := bigFixture(t)
	db.Settings["order"] = "activities,languages,skills,licences,education,experiences"
	raw, pageCount := renderBigRaw(t, db, "double")
	pages := extractPerPage(t, raw, pageCount)

	main := []string{"Profile", "Licences and certificates", "Education", "Work experience",
		"Incident Commander", "Cadet / Junior Officer"}
	rail := []string{"Contact", "Activities and interests", "Languages", "Key skills and strengths"}
	for n, page := range pages {
		lastMain, firstRail := -1, -1
		for _, m := range main {
			lastMain = max(lastMain, indexOf(page, m))
		}
		for _, r := range rail {
			if i := indexOf(page, r); i >= 0 && (firstRail < 0 || i < firstRail) {
				firstRail = i
			}
		}
		if lastMain >= 0 && firstRail >= 0 && firstRail < lastMain {
			t.Errorf("page %d: rail text (cell %d) before main column text (cell %d)", n+1, firstRail, lastMain)
		}
	}
	inOrder := func(key string, cells []string, want []string) {
		t.Helper()
		last := -1
		for _, s := range want {
			i := indexOf(cells, s)
			if i < 0 {
				t.Fatalf("%s: %q missing from %q", key, s, cells)
			}
			if i < last {
				t.Errorf("%s: %q (cell %d) is out of order in %q", key, s, i, want)
			}
			last = i
		}
	}
	flat := extract(t, raw)
	inOrder("double", flat, main)
	inOrder("double", flat, rail)
	for key, want := range map[string][]string{
		"single": {"Profile", "Activities and interests", "Languages", "Key skills and strengths",
			"Licences and certificates", "Education", "Work experience"},
		"ats": {"Summary", "Activities", "Languages", "Skills", "Licences and certifications",
			"Education", "Work experience"},
	} {
		inOrder(key, renderBig(t, db, key), want)
	}
}

// An activity with a role, an organisation and dates prints them, newest first, before the
// activities that have only a title and a text, which print as the one line they always did.
func TestActivitiesWithRoleAndDates(t *testing.T) {
	db := NewStore()
	seed(t, db, "activities", "title", "Chess", "body", "Club evenings.")
	seed(t, db, "activities", "title", "Treasurer", "role", "Treasurer", "org", "Student union",
		"date_start", "2018-09", "date_end", "2020-06", "body", "Kept the books.")
	seed(t, db, "activities", "title", "Football", "role", "Youth trainer", "org", "VV Example",
		"date_start", "2021", "is_current", "1", "body", "Two teams.")
	for _, key := range []string{"double", "single", "ats"} {
		_, cells := renderStore(t, db, key)
		for _, s := range []string{"Football, VV Example", "2021 - present", "Student union",
			"Sep 2018 - Jun 2020"} {
			if indexOf(cells, s) < 0 {
				t.Errorf("%s: %q missing from %q", key, s, cells)
			}
		}
		want := []string{"Youth trainer", "Two teams.", "Treasurer", "Kept the books.",
			"Chess: Club evenings."}
		last := -1
		for _, s := range want {
			i := indexOf(cells, s)
			if i < 0 {
				t.Fatalf("%s: %q missing from %q", key, s, cells)
			}
			if i < last {
				t.Errorf("%s: %q is out of order: %q", key, s, cells)
			}
			last = i
		}
	}
}

// Street and postcode print when filled in and shown, on the page and in the embedded JSON
// Resume, and only the city prints when they are empty.
func TestFullAddress(t *testing.T) {
	db := NewStore()
	db.Profile["city"] = "Deventer"
	db.Profile["street"], db.Profile["postcode"] = "Voorbeeldstraat 12", "7400 ZZ"
	db.Profile["hidden"] = ""
	for _, key := range []string{"double", "single", "ats"} {
		_, cells := renderStore(t, db, key)
		for _, want := range []string{"Voorbeeldstraat 12", "7400 ZZ Deventer"} {
			if indexLike(cells, want) < 0 {
				t.Errorf("%s: %q missing from %q", key, want, cells)
			}
		}
	}
	data, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	var js struct {
		Basics struct {
			Location map[string]string `json:"location"`
		} `json:"basics"`
	}
	if err := json.Unmarshal(jsonResume(data), &js); err != nil {
		t.Fatal(err)
	}
	if l := js.Basics.Location; l["address"] != "Voorbeeldstraat 12" || l["postalCode"] != "7400 ZZ" {
		t.Errorf("resume.json location = %v", l)
	}

	db.Profile["street"], db.Profile["postcode"] = "", ""
	_, cells := renderStore(t, db, "double")
	if indexOf(cells, "Deventer") < 0 || indexLike(cells, "Voorbeeldstraat") >= 0 {
		t.Errorf("without a street only the city prints: %q", cells)
	}
}

var englishDate = regexp.MustCompile(`\b(Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec) \d{4}`)

// A Dutch CV prints its dates the short Dutch way and no English date word anywhere.
func TestDutchDatesAndNoEnglishMonth(t *testing.T) {
	db := loadFixture(t, "dutchfixture")
	for _, key := range []string{"double", "single", "ats"} {
		_, cells := renderStore(t, db, key)
		for _, want := range []string{"mrt 2024 - jul 2024", "sep 2023 - heden", "Werkervaring",
			"Opleidingen", "Hogeschool Lindewaard, Deventer · verwachte afronding jul 2029"} {
			if indexOf(cells, latin1(want)) < 0 {
				t.Errorf("%s: %q missing from %q", key, want, cells)
			}
		}
		for _, c := range cells {
			if m := englishDate.FindString(c); m != "" {
				t.Errorf("%s: an English date %q in %q", key, m, c)
			}
			for _, w := range []string{"present", "expected completion", "until", "Work experience"} {
				if strings.Contains(c, w) {
					t.Errorf("%s: the English word %q in %q", key, w, c)
				}
			}
		}
	}
}

// The name stays one text run in a Dutch CV, in every template.
func TestNameIsOneTextRunInDutch(t *testing.T) {
	db := loadFixture(t, "dutchfixture")
	for _, key := range []string{"double", "single", "ats"} {
		_, cells := renderStore(t, db, key)
		if indexOf(cells, "Noor Hendriks") < 0 {
			t.Errorf("%s: the name must extract as one run, got %q", key, cells[:min(4, len(cells))])
		}
	}
}
