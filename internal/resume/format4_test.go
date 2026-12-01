package resume

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A format 3 document loads as format 4 with everything it printed still printing: a street and
// a postcode that were filled in stay shown, empty ones start hidden, and an own field with a
// name and a value has the name folded into its value once, so the same words reach the page.
func TestFormat3DocumentsLoadWhole(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "dutchfixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["format"].(float64) != 3 {
		t.Fatalf("the fixture is format %v, want 3", doc["format"])
	}
	doc["tables"].(map[string]any)["extra_lines"] = []map[string]string{
		{"id": "1", "pos": "0", "archived": "0", "label": "Driving licence", "value": "B"},
		{"id": "2", "pos": "1", "archived": "0", "label": "", "value": "github.com/an-account"},
		{"id": "3", "pos": "2", "archived": "0", "label": "Nationality", "value": ""},
	}
	raw, _ = json.Marshal(doc)
	old, db := loadRaw(t, raw)
	if db.Format != format {
		t.Fatalf("format = %d, want %d", db.Format, format)
	}
	// every value but the folded one is as it was
	for k, v := range old.Profile {
		// the headline moved from the profile into every profile text
		if k == "headline" {
			for _, r := range db.table("descriptions") {
				if r["headline"] != v {
					t.Errorf("descriptions/%s headline = %q, want the profile's %q", r["id"], r["headline"], v)
				}
			}
			continue
		}
		if db.Profile[k] != v {
			t.Errorf("profile %s = %q, want %q", k, db.Profile[k], v)
		}
	}
	for table, rows := range old.Tables {
		for _, r := range rows {
			got := db.row(table, r["id"])
			if got == nil {
				t.Fatalf("%s/%s is gone", table, r["id"])
			}
			for k, v := range r {
				if table == "extra_lines" && r["id"] == "1" && k == "value" {
					continue
				}
				// a resume shows one profile text, so a second one shown is hidden on loading
				if table == "descriptions" && k == "archived" {
					continue
				}
				if got[k] != v {
					t.Errorf("%s/%s %s = %q, want %q", table, r["id"], k, got[k], v)
				}
			}
		}
	}
	if got := db.row("extra_lines", "1"); got["value"] != "Driving licence: B" || got["label"] != "Driving licence" {
		t.Errorf("own field 1 is %v, want the name folded into the value and kept as the name", got)
	}
	if db.Profile["hidden"] != "" {
		t.Errorf("a filled in street and postcode were hidden: %q", db.Profile["hidden"])
	}
	// every saved version starts from the same list, so it prints what it printed before
	if len(db.Resumes) == 0 {
		t.Fatal("the fixture has no saved versions to carry forward")
	}
	for _, r := range db.Resumes {
		if h, ok := r["hidden"]; !ok || h != "" {
			t.Errorf("version %s: hidden = %q (%v), want an empty list", r["id"], h, ok)
		}
	}
	d, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	if d.Street != "Voorbeeldstraat 12" || d.Postcode != "7400 ZZ" {
		t.Errorf("the address no longer prints: %q %q", d.Street, d.Postcode)
	}
	want := []string{"Driving licence: B", "github.com/an-account"}
	if strings.Join(d.ExtraLines, "|") != strings.Join(want, "|") {
		t.Errorf("own fields print %q, want %q", d.ExtraLines, want)
	}
	// The fold happens once: a second load leaves the value alone.
	again, err := LoadStore(db.Dump())
	if err != nil {
		t.Fatal(err)
	}
	if v := again.row("extra_lines", "1")["value"]; v != "Driving licence: B" {
		t.Errorf("a second load changed the value to %q", v)
	}

	// The same document without an address hides the two empty fields and nothing else.
	_, db = loadRaw(t, []byte(strings.NewReplacer(`"Voorbeeldstraat 12"`, `""`, `"7400 ZZ"`, `""`).Replace(string(raw))))
	if db.Profile["hidden"] != "street,postcode" {
		t.Errorf("empty street and postcode: hidden = %q, want street,postcode", db.Profile["hidden"])
	}
	for _, r := range db.Resumes {
		if r["hidden"] != "street,postcode" {
			t.Errorf("version %s with no address: hidden = %q, want street,postcode", r["id"], r["hidden"])
		}
	}

	// A format 4 document whose versions hold no list of their own, as one written before the
	// list moved onto the versions, gives each the full list's. One that holds its own keeps it.
	db.Profile["hidden"] = "phone"
	delete(db.Resumes[0], "hidden")
	db.Resumes[1]["hidden"] = "email"
	again, err = LoadStore(db.Dump())
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Resumes[0]["hidden"]; got != "phone" {
		t.Errorf("a version without a list got %q, want the full list's phone", got)
	}
	if got := again.Resumes[1]["hidden"]; got != "email" {
		t.Errorf("a version's own list became %q, want email", got)
	}
}

// The eye of a personal detail belongs to the version open in the editor, like the eye of an
// entry: hiding the phone in one version leaves the other version and the full list showing it,
// and only that version's resume leaves it off.
func TestPersonalDetailEyesArePerVersion(t *testing.T) {
	db := demo(t)
	if len(db.Resumes) < 2 {
		t.Fatal("the demo needs two saved versions")
	}
	a, b := db.Resumes[0]["id"], db.Resumes[1]["id"]
	phone := db.Profile["phone"]
	if phone == "" || profileHidden(db.Profile, "phone") {
		t.Fatal("the demo needs a phone number on the resume")
	}
	before := map[string]string{"": db.Profile["hidden"], b: db.row("resumes", b)["hidden"]}
	mustAsk(t, db, "POST", "/profile/visible", form("field", "phone", "resume", a), 204)
	if !profileHidden(db.row("resumes", a), "phone") {
		t.Errorf("the phone is not hidden in version %s: %q", a, db.row("resumes", a)["hidden"])
	}
	if db.Profile["hidden"] != before[""] || db.row("resumes", b)["hidden"] != before[b] {
		t.Errorf("hiding in one version reached the full list (%q) or the other version (%q)",
			db.Profile["hidden"], db.row("resumes", b)["hidden"])
	}
	for id, want := range map[string]string{a: "", b: phone, "": phone} {
		d, err := Load(db, id)
		if err != nil {
			t.Fatal(err)
		}
		if d.Phone != want {
			t.Errorf("resume %q prints phone %q, want %q", id, d.Phone, want)
		}
	}
	// the editor draws the eye of the version open in it
	if page := mustAsk(t, db, "GET", "/?tab=profile&resume="+a, "", 200); !strings.Contains(page, `data-field="phone"`) ||
		!strings.Contains(page[strings.Index(page, `data-field="phone"`)-40:strings.Index(page, `data-field="phone"`)], "off") {
		t.Error("the open version's hidden phone is not drawn greyed")
	}
	// showing it again in that version puts it back
	mustAsk(t, db, "POST", "/profile/visible", form("field", "phone", "on", "1", "resume", a), 204)
	if profileHidden(db.row("resumes", a), "phone") {
		t.Error("the phone stayed hidden after showing it again")
	}
	// a new version starts from the list it is saved from: a copy of a version takes its list
	mustAsk(t, db, "POST", "/profile/visible", form("field", "email", "resume", a), 204)
	mustAsk(t, db, "POST", "/saved", form("name", "Copy of A", "resume", a), 303)
	if cp := db.Resumes[len(db.Resumes)-1]; cp["hidden"] != db.row("resumes", a)["hidden"] {
		t.Errorf("a copy hides %q, its version %q", cp["hidden"], db.row("resumes", a)["hidden"])
	}
	mustAsk(t, db, "POST", "/saved", form("name", "From the full list"), 303)
	if cp := db.Resumes[len(db.Resumes)-1]; cp["hidden"] != db.Profile["hidden"] {
		t.Errorf("a version saved from the full list hides %q, the full list %q", cp["hidden"], db.Profile["hidden"])
	}
	// a version that is gone is refused rather than written to the full list
	if w := ask(db, "POST", "/profile/visible", form("field", "phone", "resume", "9999")); w.Code < 400 {
		t.Errorf("a gone version answered %d", w.Code)
	}
}

// The single column template joins the contact facts on one line, but prints every own field on
// a line of its own, one under the other.
func TestOwnFieldsPrintOnLinesOfTheirOwn(t *testing.T) {
	db := fixture(t)
	seed(t, db, "extra_lines", "label", "Driving licence", "value", "Driving licence: B")
	seed(t, db, "extra_lines", "label", "Nationality", "value", "Dutch")
	for _, key := range []string{"double", "single", "ats"} {
		_, cells := renderStore(t, db, key)
		for _, want := range []string{"Driving licence: B", "Dutch"} {
			if indexOf(cells, want) < 0 {
				t.Errorf("%s: %q is not a line of its own in %q", key, want, cells)
			}
		}
		if indexLike(cells, "Nationality") >= 0 {
			t.Errorf("%s: a field name printed", key)
		}
	}
}
