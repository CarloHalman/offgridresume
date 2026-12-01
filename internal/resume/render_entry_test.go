package resume

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/go-pdf/fpdf"
)

// cell is one text run of a rendered page: where it starts (mm from the left, pt from the
// bottom) and what it says.
type cell struct {
	x, y, size float64 // size is the type size in points
	text       string
}

// fontOrCell matches a font selection or a text run, so a run can be given the size it is set at.
var fontOrCell = regexp.MustCompile(`BT /F\w+ ([\d.]+) Tf ET|BT ([\d.]+) ([\d.]+) Td \(((?:[^()\\]|\\.)*)\)\s*Tj ET`)

func renderCells(t *testing.T, data *ResumeData, key string) []cell {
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
	var out []cell
	size := 0.0
	for _, m := range fontOrCell.FindAllSubmatch(raw, -1) {
		if m[1] != nil {
			size, _ = strconv.ParseFloat(string(m[1]), 64)
			continue
		}
		x, _ := strconv.ParseFloat(string(m[2]), 64)
		y, _ := strconv.ParseFloat(string(m[3]), 64)
		out = append(out, cell{x * 25.4 / 72, y, size, string(m[4])})
	}
	return out
}

// widthOf is how wide s prints in the given Helvetica style and size, in mm.
func widthOf(style string, size float64, s string) float64 {
	p := fpdf.New("P", "mm", "A4", "")
	p.AddPage()
	p.SetFont("Helvetica", style, size)
	tr := p.UnicodeTranslatorFromDescriptor("")
	return p.GetStringWidth(tr(s))
}

func entryResume(role, org, place, dates string) *ResumeData {
	return &ResumeData{
		Name: "Test Person", Lang: "en", ShowPhoto: false,
		Jobs: []Job{{Role: role, Org: org, Place: place, Dates: dates}},
	}
}

// A role too long for the room beside the dates wraps inside that room: no run of it reaches
// the dates, the words are all there, and the dates stay on the first line.
func TestLongRoleWrapsLeftOfTheDates(t *testing.T) {
	role := "Senior Principal Staff Engineer and Technical Programme Lead for Distributed Platform Reliability"
	dates := "Jan 2018 - Mar 2022"
	for _, key := range []string{"double", "single"} {
		cells := renderCells(t, entryResume(role, "Example Org", "Example City", dates), key)
		var dateCell *cell
		for i, c := range cells {
			if c.text == dates {
				dateCell = &cells[i]
			}
		}
		if dateCell == nil {
			t.Fatalf("%s: the dates are not on the page", key)
		}
		var got []string
		for _, c := range cells {
			if c.text == dates || c.text == "" || !strings.Contains(role, c.text) {
				continue
			}
			got = append(got, c.text)
			if end := c.x + widthOf("B", 10, c.text); end > dateCell.x {
				t.Errorf("%s: %q ends at %.1fmm, over the dates that start at %.1fmm", key, c.text, end, dateCell.x)
			}
		}
		if strings.Join(got, " ") != role {
			t.Errorf("%s: the role prints as %q, want all of %q", key, got, role)
		}
		if len(got) < 2 {
			t.Errorf("%s: the long role did not wrap", key)
		}
		if first := cells[indexCell(cells, got[0])]; first.y-dateCell.y > 2 || dateCell.y-first.y > 2 {
			t.Errorf("%s: the dates are not on the first line of the role", key)
		}
	}
}

func indexCell(cells []cell, s string) int {
	for i, c := range cells {
		if c.text == s {
			return i
		}
	}
	return 0
}

// A long organisation and place line wraps inside the margin instead of running past it.
func TestLongOrganisationLineStaysInsideTheMargin(t *testing.T) {
	org := "The International Association for Applied Research and Development of Sustainable Infrastructure"
	place := "Hollowbrook Heights, The Northern Territories"
	for _, key := range []string{"double", "single"} {
		cells := renderCells(t, entryResume("Engineer", org, place, "2020"), key)
		right := 210.0 - 15 // the right margin
		var got []string
		for _, c := range cells {
			if c.text == "" || !strings.Contains(org+", "+place, c.text) || c.text == "Engineer" {
				continue
			}
			got = append(got, c.text)
			if end := c.x + widthOf("I", 9, c.text); end > right+0.01 {
				t.Errorf("%s: %q ends at %.1fmm, past the margin at %.1fmm", key, c.text, end, right)
			}
		}
		if len(got) < 2 {
			t.Errorf("%s: the long line did not wrap: %q", key, got)
		}
	}
}

// A free text date wider than its column makes room for itself instead of running into the title.
func TestLongDatesDoNotCollideWithTheTitle(t *testing.T) {
	role := "Quality Assurance and Release Engineering Lead for the Platform Group"
	dates := "Spring 2018 until the autumn of 2022"
	for _, key := range []string{"double", "single"} {
		cells := renderCells(t, entryResume(role, "", "", dates), key)
		var date *cell
		for i, c := range cells {
			if c.text == dates {
				date = &cells[i]
			}
		}
		if date == nil {
			t.Fatalf("%s: the dates are not on the page", key)
		}
		for _, c := range cells {
			if c.text != dates && c.text != "" && strings.Contains(role, c.text) {
				if end := c.x + widthOf("B", 10, c.text); end > date.x {
					t.Errorf("%s: %q ends at %.1fmm, over the dates at %.1fmm", key, c.text, end, date.x)
				}
			}
		}
	}
}

// A long name is set smaller until it fits, as one text run, in the double column and the
// plain templates. It used to run past the page edge and was cut there.
func TestLongNameFitsItsLine(t *testing.T) {
	names := []string{
		"Alexandra Maria Konstantinopoulou-Vandenberghe",
		"Maximiliana Konstantinopoulou-Vandenberghe Wolfeschlegelsteinhausen",
		"Alexandra Maria Konstantinopoulou-Vandenberghe Wolfeschlegelsteinhausen-Bergerdorff Jr",
	}
	for _, tc := range []struct {
		key, family, style string
		floor, column      float64
	}{{"double", "Times", "", 15, 130}, {"ats", "Helvetica", "B", 12, 170}} {
		for _, name := range names {
			data := &ResumeData{Name: name, Lang: "en"}
			var runs []cell
			for _, c := range renderCells(t, data, tc.key) {
				if strings.Contains(name, c.text) && len(c.text) > 3 {
					runs = append(runs, c)
				}
			}
			var joined []string
			for _, c := range runs {
				joined = append(joined, c.text)
				if c.size < tc.floor {
					t.Errorf("%s: %q is set at %.1fpt, under the floor of %.1fpt", tc.key, c.text, c.size, tc.floor)
				}
				if end := c.x + widthOf2(tc.family, tc.style, c.size, c.text); end > 195.01 {
					t.Errorf("%s: %q ends at %.1fmm, past the right margin at 195mm", tc.key, c.text, end)
				}
			}
			if strings.Join(joined, " ") != name {
				t.Errorf("%s: the name prints as %q, want %q", tc.key, joined, name)
			}
			// a name that fits at the floor size stays ONE text run: that is what a parser needs
			if fits := widthOf2(tc.family, tc.style, tc.floor, name) <= tc.column; fits != (len(runs) == 1) {
				t.Errorf("%s: %q printed as %d runs, but fits at the floor: %v", tc.key, name, len(runs), fits)
			}
		}
	}
}

func widthOf2(family, style string, size float64, s string) float64 {
	p := fpdf.New("P", "mm", "A4", "")
	p.AddPage()
	p.SetFont(family, style, size)
	return p.GetStringWidth(p.UnicodeTranslatorFromDescriptor("")(s))
}

// An imported role, organisation or title can hold a line break, which the editor has no box
// for. It prints as a space in every template, never as a break in the heading line.
func TestLineBreakInAHeadingPrintsAsASpace(t *testing.T) {
	db := NewStore()
	// an import writes rows as they are, without the editor's form in between
	for table, row := range map[string]map[string]string{
		"experiences": {"role": "Senior\nOperator", "org": "Kornelis\r\nGroup", "place": "Ghent\nBelgium"},
		"education":   {"program": "Software\nEngineering", "institution": "A\nUniversity"},
		"activities":  {"title": "Board\nmember", "role": "Chair\nperson", "org": "The\nClub"},
	} {
		if _, err := db.insert(table, row); err != nil {
			t.Fatal(err)
		}
	}
	d := mustLoad(t, db, "")
	got := []string{d.Jobs[0].Role, d.Jobs[0].Org, d.Jobs[0].Place, d.Schools[0].Role, d.Schools[0].Org,
		d.Activities[0].Title, d.Activities[0].Role, d.Activities[0].Org}
	want := []string{"Senior Operator", "Kornelis Group", "Ghent Belgium", "Software Engineering", "A University",
		"Board member", "Chair person", "The Club"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("heading value %d: %q, want %q", i, got[i], want[i])
		}
	}
	for _, tmpl := range []string{"single", "double", "ats"} {
		if _, err := Render(d, tmpl); err != nil {
			t.Errorf("%s: %v", tmpl, err)
		}
	}
}
