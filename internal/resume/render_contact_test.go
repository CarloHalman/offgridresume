package resume

import (
	"strings"
	"testing"
)

// ownFieldsStore is the fixture with two own fields, one holding a web address.
func ownFieldsStore(t *testing.T) *Store {
	t.Helper()
	db := fixture(t)
	seed(t, db, "extra_lines", "value", "GitHub: https://github.com/example/mara")
	seed(t, db, "extra_lines", "value", "Driving licence: B")
	return db
}

// The plain template prints the name, the headline and the profile summary first, then a
// Contact heading, in the word of the CV's language, with each contact fact as one whole line
// under it, then the rest. An own field is one line there too.
func TestATSContactUnderHeadingAfterProfile(t *testing.T) {
	for _, lang := range []string{"en", "de", "nl", "fr"} {
		data, err := Load(ownFieldsStore(t), "")
		if err != nil {
			t.Fatal(err)
		}
		data.Lang = lang
		_, cells := renderData(t, data, "ats")
		heading := latin1(word(lang, "contact"))
		at := func(s string) int { return indexOf(cells, latin1(s)) }
		name, summary := at(data.Name), at(atsWord(lang, "profile"))
		contact, work := indexOf(cells, heading), at(atsWord(lang, "work"))
		if name != 0 || summary < 1 || contact < 0 || work < 0 {
			t.Fatalf("%s: name at %d, profile heading at %d, Contact at %d, work heading at %d: %q",
				lang, name, summary, contact, work, cells)
		}
		if !(summary < contact && contact < work) {
			t.Errorf("%s: the order must be profile (%d), Contact (%d), work (%d)", lang, summary, contact, work)
		}
		if strings.Count(strings.Join(cells, "\n"), heading+"\n") != 1 {
			t.Errorf("%s: the Contact heading must print once", lang)
		}
		for _, line := range []string{"+1 555 0198", "mara.castellanos@example.com", "Portland, United States",
			"linkedin.com/in/maracastellanos", "GitHub: github.com/example/mara", "Driving licence: B"} {
			i := at(line)
			if i <= contact || i >= work {
				t.Errorf("%s: contact line %q is at %d, outside Contact (%d) and work (%d)", lang, line, i, contact, work)
			}
		}
	}
}

// Without a profile the Contact heading follows the headline, and without any contact fact
// there is no heading over nothing.
func TestATSContactWithoutProfileOrFacts(t *testing.T) {
	data, err := Load(fixture(t), "")
	if err != nil {
		t.Fatal(err)
	}
	data.Profile = ""
	_, cells := renderData(t, data, "ats")
	if c := indexOf(cells, "Contact"); c < 1 || indexOf(cells, "Summary") >= 0 {
		t.Errorf("Contact must come right after the name block when there is no profile: %q", cells[:6])
	}
	data.Phone, data.Email, data.City, data.Country, data.LinkedIn, data.Website = "", "", "", "", "", ""
	data.Street, data.Postcode, data.ExtraLines = "", "", nil
	_, cells = renderData(t, data, "ats")
	if indexOf(cells, "Contact") >= 0 {
		t.Error("no contact facts: no Contact heading")
	}
}
