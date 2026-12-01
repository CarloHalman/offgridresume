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
