package resume

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"offgridresume/internal/web"
)

// demo loads the example document the application ships behind its "load the example" button.
// It is generated, like every fixture here: tools/fixtures/build.py writes it from the character
// sheets in tools/fixtures/characters.md, so nothing in it is anybody's real career.
func demo(t *testing.T) *Store {
	t.Helper()
	raw, err := os.ReadFile("../../static/demo.json")
	if err != nil {
		t.Fatal(err)
	}
	db, err := LoadStore(raw)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

// The storage document has to survive a round trip through a file the user owns, because that
// file IS the save. A field that marshals but does not unmarshal loses somebody's career.
func TestDocumentRoundTrips(t *testing.T) {
	db := demo(t)
	again, err := LoadStore(db.Dump())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(db, again) {
		t.Fatal("the document did not survive marshal and unmarshal unchanged")
	}
	// Export, import, export has to be byte-identical, which is what makes an export
	// comparable and a backup verifiable. Go marshals map keys in sorted order, so this holds
	// as long as nothing in the document is a slice whose order is incidental.
	if string(db.Dump()) != string(again.Dump()) {
		t.Fatal("export, import, export is not byte-identical")
	}
}

func TestDocumentFormatIsVersioned(t *testing.T) {
	var m map[string]any
	if err := json.Unmarshal(demo(t).Dump(), &m); err != nil {
		t.Fatal(err)
	}
	if m["format"] != float64(format) {
		t.Fatalf("format = %v, want %d", m["format"], format)
	}
}

// An empty store is what a first visit gets, and it has to render rather than crash.
func TestEmptyStoreLoads(t *testing.T) {
	db := NewStore()
	d, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Photo) != 0 {
		t.Error("an empty store has no photo, and the page prints no stand-in for one")
	}
	if d.Accent != defaultAccent {
		t.Errorf("accent = %q, want the default %q", d.Accent, defaultAccent)
	}
	if _, err := Render(d, "double"); err != nil {
		t.Fatalf("an empty resume must still render: %v", err)
	}
}

// Unreadable input starts you empty rather than failing: there is no server to report the
// failure to, and a blank editor is a state the user can act on.
func TestBadDocumentStartsEmpty(t *testing.T) {
	db, err := LoadStore([]byte("this is not json"))
	if err == nil {
		t.Error("want an error describing the file")
	}
	if db == nil || db.Format != format {
		t.Fatal("want a usable empty store back anyway")
	}
}

// An import must never turn the document in the browser into something else. A file that is not
// an export is refused and no store comes back, so there is nothing for the caller to swap in.
func TestImportRefusesWhatIsNotAnExport(t *testing.T) {
	for _, in := range []string{"", "   ", "this is not json", `{"hello":1}`, `[]`, `null`, `"text"`,
		`{"format":2}`, `{"tables":{}}`, `{"format":"2","tables":{}}`, `{"format":2,"tables":[]}`} {
		db, err := LoadExport([]byte(in))
		if err == nil || db != nil {
			t.Errorf("LoadExport(%q) = %v, %v; want a refusal and no store", in, db, err)
		}
	}
}

// What the application itself writes, and what 0.1.0 wrote, is still an export.
func TestImportAcceptsAnExport(t *testing.T) {
	want := demo(t)
	got, err := LoadExport(want.Dump())
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Dump()) != string(want.Dump()) {
		t.Fatal("an export did not come back unchanged through LoadExport")
	}
	if _, err := LoadExport(NewStore().Dump()); err != nil {
		t.Fatalf("an empty export must still import: %v", err)
	}
	old, err := LoadExport([]byte(`{"format":1,"tables":{},"cvs":[{"id":"1","name":"Old"}],"cv_items":[{"cv_id":"1"}]}`))
	if err != nil || len(old.Resumes) != 1 || old.Items[0]["resume_id"] != "1" {
		t.Fatalf("a format 1 export must still import with its versions: %v", err)
	}
}

// The 16 CHECK constraints came off the schema and onto the registry. Fifteen were the same
// length(trim(x)) > 0, and this is the loop that replaced them.
func TestRequiredFieldsAreRejected(t *testing.T) {
	db := demo(t)
	if _, err := db.insert("skills", map[string]string{"name": "   "}); err == nil {
		t.Fatal("a blank required field must be refused")
	}
	if _, err := db.insert("skills", map[string]string{"name": "Welding"}); err != nil {
		t.Fatalf("a filled field must be accepted: %v", err)
	}
	// and the message has to survive the trip through fail() as something a person can act on
	w := web.NewResponse()
	_, err := db.insert("experiences", map[string]string{"org": "", "role": "Fitter"})
	if err == nil {
		t.Fatal("want an error")
	}
	fail(w, err)
	if w.Code != web.StatusBadRequest || !strings.Contains(w.Text(), "A job needs an employer") {
		t.Fatalf("got %d %q", w.Code, w.Text())
	}
}

// Deleting a job takes its bullets with it. The desktop schema did this with a foreign key and
// never wrote it by hand, so leaving it out here would strand rows nothing can reach.
func TestDeletingAJobTakesItsBullets(t *testing.T) {
	db := demo(t)
	job := db.Tables["experiences"][0]["id"]
	before := 0
	for _, b := range db.Tables["bullets"] {
		if b["experience_id"] == job {
			before++
		}
	}
	if before == 0 {
		t.Fatal("the fixture should have a job with bullets")
	}
	db.remove("experiences", job)
	for _, b := range db.Tables["bullets"] {
		if b["experience_id"] == job {
			t.Fatal("a bullet outlived the job it belongs to")
		}
	}
}

// A saved version deleted takes its tick list with it, the other cascade the schema had.
func TestDeletingAVersionTakesItsTicks(t *testing.T) {
	db := demo(t)
	id := db.Resumes[0]["id"]
	db.remove("resumes", id)
	for _, it := range db.Items {
		if it["resume_id"] == id {
			t.Fatal("a cv_items row outlived its saved version")
		}
	}
}

// Work experience reads newest first until you drag a row, and from then on your order is the
// order. An automatic sort that silently undoes a deliberate move is worse than no sort.
func TestDragSwitchesExperiencesToManualOrder(t *testing.T) {
	// a fresh document, not the fixture: the fixture already carries the manual-order flag,
	// which is the state this test is about reaching
	db := NewStore()
	if orderOf(db, "experiences") != byDate {
		t.Fatal("experiences should start in date order")
	}
	setSetting(db, "manual_order.experiences", "1")
	if orderOf(db, "experiences") != byPos {
		t.Fatal("a deliberate drag should switch the list to manual order for good")
	}
	if orderOf(db, "skills") != byPos {
		t.Fatal("every other list is always in manual order")
	}
}

// The photo pipeline: any JPEG, PNG or GIF in, one square 600px JPEG out.
func TestPreparePhotoProducesASquare(t *testing.T) {
	src := placeholderPhoto() // a 300x300 JPEG, which is a fine stand-in for an upload
	out, err := preparePhoto(src, Crop{OffX: 0.5, OffY: 0.28, Zoom: 1}, 600)
	if err != nil {
		t.Fatal(err)
	}
	w, h := jpegSize(t, out)
	if w != 600 || h != 600 {
		t.Fatalf("got %dx%d, want 600x600", w, h)
	}
	if !strings.HasPrefix(string(out[:3]), "\xff\xd8\xff") {
		t.Error("want a JPEG")
	}
}
