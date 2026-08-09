package resume

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOldDocumentWithoutNameSetsLoadsIntact is the migration test the feature brief for
// renamable section names asked for: a document written before names.go existed carries
// neither "name_sets" nor a "name_set" setting at all, not even as an empty value, because the
// keys did not exist yet. It has to load with everything else intact and behave exactly as the
// built-in English set, which is what a missing map key already resolves to (see names.go's
// own doc comment) — there is no migration to write, only this to prove.
func TestOldDocumentWithoutNameSetsLoadsIntact(t *testing.T) {
	var m map[string]any
	if err := json.Unmarshal(demo(t).Dump(), &m); err != nil {
		t.Fatal(err)
	}
	delete(m["tables"].(map[string]any), "name_sets")
	delete(m["settings"].(map[string]any), "name_set")
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}

	db, err := LoadStore(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := getSetting(db, "name_set"); got != "" {
		t.Errorf("name_set = %q, want the built-in default", got)
	}
	for _, s := range nameableSections() {
		if got := sectionHeading(db, "", s); got != s.Title {
			t.Errorf("section %s: heading %q, want the built-in %q", s.Table, got, s.Title)
		}
	}
	d, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Headings) != 0 {
		t.Errorf("an old document with no set in play must render with no overrides, got %v", d.Headings)
	}
	if _, err := Render(d, "double"); err != nil {
		t.Fatalf("an old document must still render: %v", err)
	}
}

// TestNewNameSetStartsEmpty: a freshly created set holds nothing but its own name. It used to
// arrive as a copy of the English words, which read as helpful and was not: a copy has to be
// kept in step by hand, and a box holding "Skills" cannot be told apart from a box left alone.
// Empty boxes show the English word as a placeholder instead, so nothing is hidden and a blank
// keeps whatever the built-in says.
func TestNewNameSetStartsEmpty(t *testing.T) {
	db := demo(t)
	if w := ask(db, "POST", "/names", "name=Dutch"); w.Code != 204 {
		t.Fatalf("create: %d %s", w.Code, w.Text())
	}
	rows := db.table("name_sets")
	if len(rows) != 1 {
		t.Fatalf("want one set, got %d", len(rows))
	}
	row := rows[0]
	if row["name"] != "Dutch" {
		t.Fatalf("the set lost its own name: %q", row["name"])
	}
	for _, s := range nameableSections() {
		if got := row[headingKey(s.Table)]; got != "" {
			t.Errorf("%s: heading seeded with %q, a new set holds nothing", s.Table, got)
		}
		for _, f := range s.Fields {
			if got := row[fieldKey(s.Table, f.Name)]; got != "" {
				t.Errorf("%s.%s: label seeded with %q, a new set holds nothing", s.Table, f.Name, got)
			}
		}
	}
	// and an empty set changes nothing about what is drawn
	id := row["id"]
	for _, s := range nameableSections() {
		if got := sectionHeading(db, id, s); got != s.Title {
			t.Errorf("%s: an empty set drew %q, want the built-in %q", s.Table, got, s.Title)
		}
	}
}

// TestBuiltInIsNotOfferedAsASet: the English wording is the fallback, not a row and not a card
// on the screen. Listing it implied there is one correct English, when a resume written for
// Dublin and one for Denver want different words.
func TestBuiltInIsNotOfferedAsASet(t *testing.T) {
	db := demo(t)
	if got := nameSetEdits(db); len(got) != 0 {
		t.Fatalf("nothing has been created, so nothing should be listed, got %d", len(got))
	}
	if w := ask(db, "POST", "/names", "name=Dutch"); w.Code != 204 {
		t.Fatalf("create: %d %s", w.Code, w.Text())
	}
	got := nameSetEdits(db)
	if len(got) != 1 || got[0].Name != "Dutch" {
		t.Fatalf("want only the set that was made, got %+v", got)
	}
}

// TestHeadingAndFieldOverridesReachUIAndPDF is the display-layer promise itself: one set drives
// the rail, the editor's own heading, the field label inside its dialog, AND the words.go key
// the renderer prints on the page, from the same override.
func TestHeadingAndFieldOverridesReachUIAndPDF(t *testing.T) {
	db := demo(t)
	id, err := db.insert("name_sets", map[string]string{
		"name":                          "Dutch",
		headingKey("experiences"):       "Werkervaring",
		fieldKey("experiences", "org"):  "Werkgever",
		fieldKey("experiences", "role"): "Functie",
	})
	if err != nil {
		t.Fatal(err)
	}
	setSetting(db, "name_set", id)

	// The rail tab, the screen's own <h1> and the field label in its add/edit dialog.
	w := ask(db, "GET", "/?tab=experiences", "")
	if w.Code != 200 {
		t.Fatalf("got %d %s", w.Code, w.Text())
	}
	body := w.Text()
	for _, want := range []string{"Werkervaring", "Werkgever", "Functie"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q from the rendered editor", want)
		}
	}
	if strings.Contains(body, ">Experience<") {
		t.Error("the English heading is still on screen once a set overrides it")
	}

	// The same override reaches the printed page.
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
	if indexOf(cells, "Werkervaring") < 0 {
		t.Errorf("the PDF heading was not overridden: %q", cells)
	}
	if indexOf(cells, "Work experience") >= 0 {
		t.Errorf("the built-in English heading is still on the page: %q", cells)
	}
}

// TestBlankOverrideFallsBackToEnglish: clearing a box has to return that heading to the
// built-in word, not leave it blank on the page or on screen.
func TestBlankOverrideFallsBackToEnglish(t *testing.T) {
	db := demo(t)
	skills, _ := sectionFor("skills")
	id, err := db.insert("name_sets", map[string]string{"name": "Dutch", headingKey("skills"): "Vaardigheden"})
	if err != nil {
		t.Fatal(err)
	}
	if got := sectionHeading(db, id, skills); got != "Vaardigheden" {
		t.Fatalf("got %q, want the override", got)
	}
	if err := db.update("name_sets", id, map[string]string{headingKey("skills"): ""}); err != nil {
		t.Fatal(err)
	}
	if got := sectionHeading(db, id, skills); got != "Skills" {
		t.Errorf("a blank override did not fall back to English, got %q", got)
	}
	if got := renderHeadings(db, id)["skills"]; got != "" {
		t.Errorf("a blank override must not reach the renderer as text, got %q", got)
	}
}

// TestBuiltInSetCannotBeEditedOrDeleted: id "" is never a row, so the same routes that edit or
// delete a real set find nothing to act on.
func TestBuiltInSetCannotBeEditedOrDeleted(t *testing.T) {
	db := demo(t)
	if w := ask(db, "POST", "/names/", "h:skills=Vaardigheden"); w.Code != 404 {
		t.Fatalf("saving over the built-in set = %d, want 404", w.Code)
	}
	before := len(db.table("name_sets"))
	if w := ask(db, "POST", "/names//delete", ""); w.Code != 204 {
		t.Fatalf("delete on the built-in set = %d, want 204 (nothing to delete)", w.Code)
	}
	if after := len(db.table("name_sets")); after != before {
		t.Fatalf("deleting the built-in set changed the table: %d rows, was %d", after, before)
	}
	skills, _ := sectionFor("skills")
	if got := sectionHeading(db, "", skills); got != "Skills" {
		t.Errorf("the built-in set no longer reads as English: %q", got)
	}
}

// TestDeletingANameSetInUseFallsBack: the pool default and any version pointing at a deleted
// set must not go on referencing an id nothing answers to.
func TestDeletingANameSetInUseFallsBack(t *testing.T) {
	db := demo(t)
	if w := ask(db, "POST", "/names", "name=Dutch"); w.Code != 204 {
		t.Fatalf("create: %d %s", w.Code, w.Text())
	}
	id := db.table("name_sets")[0]["id"]
	resumeID := db.Resumes[0]["id"]
	if w := ask(db, "POST", "/names/active", "key="+id); w.Code != 204 {
		t.Fatalf("set pool default: %d %s", w.Code, w.Text())
	}
	if w := ask(db, "POST", "/names/active", "resume="+resumeID+"&key="+id); w.Code != 204 {
		t.Fatalf("set version's own: %d %s", w.Code, w.Text())
	}
	if w := ask(db, "POST", "/names/"+id+"/delete", ""); w.Code != 204 {
		t.Fatalf("delete: %d %s", w.Code, w.Text())
	}
	if got := getSetting(db, "name_set"); got != "" {
		t.Errorf("the pool default still points at the deleted set: %q", got)
	}
	if got := db.row("resumes", resumeID)["name_set"]; got != "" {
		t.Errorf("the version still points at the deleted set: %q", got)
	}
	// and the resolvers themselves must not need the cleanup above to behave: an id that
	// points at nothing already reads as "no override" on its own
	skills, _ := sectionFor("skills")
	if got := sectionHeading(db, id, skills); got != "Skills" {
		t.Errorf("a deleted set's id still resolves to something other than English: %q", got)
	}
}

// TestTwoSavedVersionsCanUseDifferentNameSets: each saved version remembers its own set, the
// same way it already remembers its own template and accent.
func TestTwoSavedVersionsCanUseDifferentNameSets(t *testing.T) {
	db := demo(t)
	if w := ask(db, "POST", "/names", "name=Dutch"); w.Code != 204 {
		t.Fatalf("create: %d %s", w.Code, w.Text())
	}
	dutch := db.table("name_sets")[0]["id"]
	if w := ask(db, "POST", "/names/"+dutch, "h:languages=Talen"); w.Code != 204 {
		t.Fatalf("save names: %d %s", w.Code, w.Text())
	}
	if len(db.Resumes) < 2 {
		t.Fatal("the fixture must carry at least two saved versions for this test to mean anything")
	}
	one, two := db.Resumes[0]["id"], db.Resumes[1]["id"]
	if w := ask(db, "POST", "/names/active", "resume="+one+"&key="+dutch); w.Code != 204 {
		t.Fatalf("bind version one: %d %s", w.Code, w.Text())
	}
	// version two is left on the built-in set entirely deliberately

	dOne, err := Load(db, one)
	if err != nil {
		t.Fatal(err)
	}
	dTwo, err := Load(db, two)
	if err != nil {
		t.Fatal(err)
	}
	if dOne.Headings["languages"] != "Talen" {
		t.Errorf("version one did not pick up its own set: %+v", dOne.Headings)
	}
	if dTwo.Headings["languages"] == "Talen" {
		t.Error("version two picked up version one's set")
	}
}
