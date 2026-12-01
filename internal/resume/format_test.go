package resume

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// rawDoc is a stored document read without the Store's own loading, so a test can compare
// what a file held with what LoadStore made of it.
type rawDoc struct {
	Format   int                            `json:"format"`
	Profile  map[string]string              `json:"profile"`
	Photo    string                         `json:"photo"`
	Tables   map[string][]map[string]string `json:"tables"`
	Resumes  []map[string]string            `json:"resumes"`
	Items    []map[string]string            `json:"resume_items"`
	Settings map[string]string              `json:"settings"`
	Seq      map[string]int                 `json:"seq"`
}

// format2Gone is every key format 3 drops, with what replaced it: pin_top became the order and
// the name set choice went with the name sets.
var format2Gone = map[string]bool{"pin_top": true, "name_set": true}

// everyValueKept fails for any value in old that the loaded store no longer holds, apart from
// the keys format 3 drops on purpose and the version names in renamed (a duplicate name is
// made unique).
func everyValueKept(t *testing.T, old rawDoc, db *Store, renamed map[string]string) {
	t.Helper()
	for k, v := range old.Profile {
		// the headline moved from the profile into every profile text
		if k == "headline" {
			for _, r := range db.table("descriptions") {
				if r["headline"] != v {
					t.Errorf("descriptions/%s headline = %q, want the profile's %q", r["id"], r["headline"], v)
				}
			}
			if _, ok := db.Profile[k]; ok && len(db.table("descriptions")) > 0 {
				t.Error("the profile still holds a headline")
			}
			continue
		}
		if db.Profile[k] != v {
			t.Errorf("profile %s = %q, want %q", k, db.Profile[k], v)
		}
	}
	if db.Photo != old.Photo {
		t.Error("the photo changed")
	}
	for table, rows := range old.Tables {
		if table == "name_sets" {
			continue
		}
		if len(db.Tables[table]) != len(rows) {
			t.Errorf("%s: %d rows, want %d", table, len(db.Tables[table]), len(rows))
		}
		for _, r := range rows {
			got := db.row(table, r["id"])
			if got == nil {
				t.Errorf("%s/%s is gone", table, r["id"])
				continue
			}
			for k, v := range r {
				// a resume shows one profile text, so a second one shown is hidden on loading
				if table == "descriptions" && k == "archived" {
					continue
				}
				if got[k] != v {
					t.Errorf("%s/%s %s = %q, want %q", table, r["id"], k, got[k], v)
				}
			}
		}
		if table == "descriptions" {
			// the first text shown stays shown, and no other does
			first := ""
			for _, r := range rows {
				if r["archived"] != "1" && (first == "" || atoi(r["pos"]) < atoi(db.row(table, first)["pos"])) {
					first = r["id"]
				}
			}
			for _, r := range db.table(table) {
				if want := r["id"] == first; (r["archived"] != "1") != want {
					t.Errorf("descriptions/%s shown = %v, want %v", r["id"], r["archived"] != "1", want)
				}
			}
		}
	}
	if len(db.Resumes) != len(old.Resumes) {
		t.Errorf("%d saved versions, want %d", len(db.Resumes), len(old.Resumes))
	}
	for _, r := range old.Resumes {
		got := db.row("resumes", r["id"])
		if got == nil {
			t.Errorf("saved version %s is gone", r["id"])
			continue
		}
		for k, v := range r {
			if k == "job_title" && renamed[r["id"]] != "" {
				v = renamed[r["id"]]
			}
			if !format2Gone[k] && got[k] != v {
				t.Errorf("saved version %s %s = %q, want %q", r["id"], k, got[k], v)
			}
		}
	}
	if !reflect.DeepEqual(db.Items, old.Items) && !(len(old.Items) == 0 && len(db.Items) == 0) {
		t.Error("the tick lists of the saved versions changed")
	}
	for k, v := range old.Settings {
		if !format2Gone[k] && db.Settings[k] != v {
			t.Errorf("setting %s = %q, want %q", k, db.Settings[k], v)
		}
	}
	for k, v := range old.Seq {
		if k != "name_sets" && db.Seq[k] < v {
			t.Errorf("seq %s went back from %d to %d", k, v, db.Seq[k])
		}
	}
}

func loadRaw(t *testing.T, raw []byte) (rawDoc, *Store) {
	t.Helper()
	var old rawDoc
	if err := json.Unmarshal(raw, &old); err != nil {
		t.Fatal(err)
	}
	db, err := LoadStore(raw)
	if err != nil {
		t.Fatal(err)
	}
	return old, db
}

// The shipped example and both fixtures as format 2 wrote them (testdata/format2: demo.json
// was byte identical to testdata/fixture.json). Each has to load as format 3 with every value
// still in it, gain the new columns blank, and still render every saved version.
func TestFormat2DocumentsLoadWhole(t *testing.T) {
	for _, name := range []string{"demo.json", "bigfixture.json"} {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", "format2", name))
			if err != nil {
				t.Fatal(err)
			}
			old, db := loadRaw(t, raw)
			if old.Format != 2 {
				t.Fatalf("the snapshot is format %d, want 2", old.Format)
			}
			if db.Format != format {
				t.Fatalf("format = %d, want %d", db.Format, format)
			}
			everyValueKept(t, old, db, nil)
			for table, cols := range map[string][]string{
				"experiences": {"body"},
				"education":   {"body", "is_current"},
				"bullets":     {"education_id"},
				"activities":  {"role", "org", "date_start", "date_end", "is_current"},
			} {
				for _, r := range db.Tables[table] {
					for _, c := range cols {
						if _, ok := r[c]; !ok {
							t.Errorf("%s/%s has no %s", table, r["id"], c)
						}
					}
				}
			}
			for _, m := range append([]map[string]string{db.Settings}, db.Resumes...) {
				if m["lang"] != "en" || m["order"] != strings.Join(orderKeys, ",") {
					t.Errorf("lang %q order %q, want the defaults", m["lang"], m["order"])
				}
				if _, ok := m["pin_top"]; ok {
					t.Error("pin_top survived the migration")
				}
			}
			for _, id := range append([]string{""}, idsOf(db.Resumes)...) {
				d, err := Load(db, id)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := Render(d, "double"); err != nil {
					t.Fatalf("version %q no longer renders: %v", id, err)
				}
			}
		})
	}
}

func idsOf(rows []map[string]string) []string {
	var ids []string
	for _, r := range rows {
		ids = append(ids, r["id"])
	}
	return ids
}

// handMade is a format 2 document holding what the fixtures do not: a name set chosen by the
// pool and by one version, credentials pinned on the pool and on that version, a second
// version under the same name, a study still running with an expected end, and dates of a
// year alone.
const handMade = `{
 "format": 2,
 "photo": "",
 "profile": {"id": "1", "full_name": "Ada Example", "headline": "Fitter", "city": "Utrecht",
  "country": "Netherlands", "phone": "", "email": "ada@example.com", "linkedin": "",
  "website": "", "extras": "", "updated_at": "2026-01-01 10:00:00"},
 "tables": {
  "descriptions": [{"id": "1", "label": "Main", "body": "Hands on.", "pos": "0", "archived": "0"}],
  "experiences": [{"id": "1", "org": "Acme", "role": "Fitter", "place": "Utrecht",
   "is_current": "1", "date_start": "2019", "date_end": "", "pos": "0", "archived": "0"}],
  "bullets": [{"id": "1", "experience_id": "1", "body": "Fitted things.", "pos": "0", "archived": "0"}],
  "education": [
   {"id": "1", "institution": "ROC Midden", "program": "Mechatronics", "place": "Utrecht",
    "date_start": "2022-09", "date_end": "", "expected_end": "2026-07", "note": "",
    "pos": "0", "archived": "0"},
   {"id": "2", "institution": "Example College", "program": "VMBO", "place": "",
    "date_start": "2018", "date_end": "2022", "expected_end": "", "note": "with honours",
    "pos": "1", "archived": "0"}],
  "certificates": [],
  "skills": [{"id": "1", "name": "Welding", "pos": "0", "archived": "0"}],
  "licences": [{"id": "1", "name": "VCA Basic", "issuer": "SSVV", "expires": "2030-06",
   "pos": "0", "archived": "0"}],
  "languages": [],
  "activities": [{"id": "1", "title": "Football club", "body": "Youth trainer.", "pos": "0",
   "archived": "0"}],
  "extra_lines": [],
  "name_sets": [{"id": "1", "name": "Dutch", "h:skills": "Vaardigheden"}]
 },
 "resumes": [
  {"id": "1", "job_title": "Stage", "company": "", "template": "single", "accent": "1f4e79",
   "show_photo": "0", "pin_top": "licences", "name_set": "1", "max_pages": "1", "folder": "",
   "pos": "0", "archived": "0", "created_at": "2026-01-02 10:00:00", "updated_at": "2026-01-02 10:00:00"},
  {"id": "2", "job_title": "stage ", "company": "Beta", "template": "double", "accent": "1f4e79",
   "show_photo": "1", "pin_top": "", "name_set": "", "max_pages": "1", "folder": "beta",
   "pos": "0", "archived": "0", "created_at": "2026-01-03 10:00:00", "updated_at": "2026-01-03 10:00:00"}],
 "resume_items": [
  {"resume_id": "1", "kind": "experiences", "item_id": "1", "pos": "0", "override": ""},
  {"resume_id": "1", "kind": "bullets", "item_id": "1", "pos": "0", "override": ""},
  {"resume_id": "1", "kind": "licences", "item_id": "1", "pos": "0", "override": ""},
  {"resume_id": "2", "kind": "education", "item_id": "1", "pos": "0", "override": ""}],
 "settings": {"accent": "1f4e79", "default_template": "double", "out_dir": "",
  "pin_top": "licences", "show_photo": "1", "name_set": "1", "theme": "light"},
 "seq": {"descriptions": 2, "experiences": 2, "bullets": 2, "education": 3, "skills": 2,
  "licences": 2, "activities": 2, "name_sets": 2, "resumes": 3}
}`

func TestHandMadeFormat2DocumentMigrates(t *testing.T) {
	old, db := loadRaw(t, []byte(handMade))
	everyValueKept(t, old, db, map[string]string{"2": "stage (2)"})

	if _, ok := db.Tables["name_sets"]; ok {
		t.Error("the name sets survived the migration")
	}
	if _, ok := db.Seq["name_sets"]; ok {
		t.Error("the name set counter survived the migration")
	}
	pinned := "licences,experiences,education,skills,languages,activities"
	if got := db.Settings["order"]; got != pinned {
		t.Errorf("pool order = %q, want the credentials first: %q", got, pinned)
	}
	if got := db.row("resumes", "1")["order"]; got != pinned {
		t.Errorf("pinned version order = %q, want %q", got, pinned)
	}
	if got := db.row("resumes", "2")["order"]; got != strings.Join(orderKeys, ",") {
		t.Errorf("unpinned version order = %q, want the default", got)
	}
	if got := db.row("resumes", "2")["job_title"]; got != "stage (2)" {
		t.Errorf("a second version named like the first is %q, want it made unique", got)
	}
	if cur := db.row("education", "1")["is_current"]; cur != "1" {
		t.Errorf("a study with only an expected end has is_current %q, want 1", cur)
	}
	if cur := db.row("education", "2")["is_current"]; cur != "0" {
		t.Errorf("a finished study has is_current %q, want 0", cur)
	}

	// The pin still prints where it did, and the dates read as before.
	for id, want := range map[string]string{"": "licences", "1": "licences", "2": ""} {
		d, err := Load(db, id)
		if err != nil {
			t.Fatal(err)
		}
		if d.PinTop != want {
			t.Errorf("version %q: PinTop %q, want %q", id, d.PinTop, want)
		}
	}
	d, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Schools[0].Dates; got != "Sep 2022 - present" {
		t.Errorf("study dates = %q", got)
	}
	if got := d.Jobs[0].Dates; got != "2019 - present" {
		t.Errorf("job dates = %q", got)
	}
	for _, tmpl := range []string{"double", "single", "ats"} {
		if _, err := Render(d, tmpl); err != nil {
			t.Fatalf("%s: %v", tmpl, err)
		}
	}
}

// A format 3 document with every new field filled survives export, import, export byte for
// byte, and every new value is still there after the import.
func TestFormat3RoundTripsByteIdentical(t *testing.T) {
	_, db := loadRaw(t, []byte(handMade))
	db.Profile["street"], db.Profile["postcode"] = "Voorbeeldstraat 1", "3511 AA"
	db.row("experiences", "1")["body"] = "Kept the line running."
	edu := db.row("education", "1")
	edu["body"], edu["date_end"], edu["is_current"] = "Projects and subjects.", "2026", "0"
	if _, err := db.insert("bullets", map[string]string{"experience_id": "", "education_id": "1",
		"body": "Built a sorting robot."}); err != nil {
		t.Fatal(err)
	}
	act := db.row("activities", "1")
	act["role"], act["org"], act["date_start"], act["date_end"], act["is_current"] =
		"Trainer", "VV Example", "2020-03", "", "1"
	v := db.row("resumes", "1")
	v["description"], v["lang"], v["order"] = "For the internship.", "nl",
		"education,experiences,skills,licences,languages,activities"
	db.Settings["lang"] = "it"

	first := db.Dump()
	again, err := LoadStore(first)
	if err != nil {
		t.Fatal(err)
	}
	if string(again.Dump()) != string(first) {
		t.Fatal("export, import, export is not byte identical for a format 3 document")
	}
	if !reflect.DeepEqual(db, again) {
		t.Fatal("the format 3 document changed on import")
	}
	if again.Profile["street"] != "Voorbeeldstraat 1" || again.row("resumes", "1")["lang"] != "nl" ||
		again.row("education", "1")["date_end"] != "2026" || again.Settings["lang"] != "it" {
		t.Fatal("a format 3 value was lost on import")
	}
	// Deleting the study takes its own bullet with it and leaves the job's alone.
	again.remove("education", "1")
	for _, b := range again.Tables["bullets"] {
		if b["education_id"] == "1" {
			t.Error("a study's bullet outlived the study")
		}
	}
	if again.row("bullets", "1") == nil {
		t.Error("deleting a study took a job's bullet")
	}
}

// A document that never collected a street does not carry the key at all.
func TestStreetIsNotCollectedUnlessTyped(t *testing.T) {
	for _, gone := range optionalProfileCols {
		if _, ok := NewStore().Profile[gone]; ok {
			t.Errorf("a new document carries %q", gone)
		}
	}
}

// A year alone is a date: typed in a form it is stored as typed, and it survives a reload.
func TestYearOnlyDatesAreStoredAsTyped(t *testing.T) {
	db := NewStore()
	if w := ask(db, "POST", "/entries/experiences",
		"org=Acme&role=Fitter&date_start_y=2019&date_end_y=2021&date_end_m=03"); w.Code != 204 {
		t.Fatalf("add a job: %d %s", w.Code, w.Text())
	}
	if w := ask(db, "POST", "/entries/education",
		"institution=ROC&program=Mechatronics&date_start_y=2018&date_end_y=2022&expected_end_y=2022"); w.Code != 204 {
		t.Fatalf("add a study: %d %s", w.Code, w.Text())
	}
	if w := ask(db, "POST", "/entries/licences", "name=VCA&expires_y=2030"); w.Code != 204 {
		t.Fatalf("add a licence: %d %s", w.Code, w.Text())
	}
	again, err := LoadStore(db.Dump())
	if err != nil {
		t.Fatal(err)
	}
	job, study, lic := again.Tables["experiences"][0], again.Tables["education"][0], again.Tables["licences"][0]
	for _, c := range []struct{ got, want string }{
		{job["date_start"], "2019"}, {job["date_end"], "2021-03"},
		{study["date_start"], "2018"}, {study["date_end"], "2022"}, {study["expected_end"], "2022"},
		{lic["expires"], "2030"},
	} {
		if c.got != c.want {
			t.Errorf("stored %q, want %q", c.got, c.want)
		}
	}
	d, err := Load(again, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Jobs[0].Dates; got != "2019 - Mar 2021" {
		t.Errorf("job dates print as %q", got)
	}
}

// The language and the order are cleaned on every load: a hand edited file cannot hand the
// renderer a language it does not know or a section twice.
func TestLanguageAndOrderAreCleaned(t *testing.T) {
	db := NewStore()
	db.Settings["lang"], db.Settings["order"] = "xx", "skills, bogus,skills,descriptions"
	again, err := LoadStore(db.Dump())
	if err != nil {
		t.Fatal(err)
	}
	if again.Settings["lang"] != "en" {
		t.Errorf("lang = %q, want en", again.Settings["lang"])
	}
	if want := "skills,experiences,education,licences,languages,activities"; again.Settings["order"] != want {
		t.Errorf("order = %q, want %q", again.Settings["order"], want)
	}
	back := moveOrderKey([]string{"licences", "education", "experiences", "skills", "languages", "activities"},
		"licences", false)
	if got := strings.Join(back, ","); got != "education,licences,experiences,skills,languages,activities" {
		t.Errorf("unpinning puts the credentials at %q, want right after education", got)
	}
}
