package resume

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/go-pdf/fpdf"
)

// cell is one text run of a rendered page: where it starts (mm from the left, pt from the
// bottom) and what it says.
type cell struct {
	x, y float64
	text string
}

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
	for _, m := range textAt.FindAllSubmatch(raw, -1) {
		x, _ := strconv.ParseFloat(string(m[1]), 64)
		y, _ := strconv.ParseFloat(string(m[2]), 64)
		out = append(out, cell{x * 25.4 / 72, y, string(m[3])})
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
