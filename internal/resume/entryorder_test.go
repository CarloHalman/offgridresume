package resume

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Each saved version keeps its own order of the entries. A drag with a version open lands in that
// version only, and a drag in the full list lands in no version.

// orderStore holds three jobs with dates, three bullet points under the first and two under the
// second, three skills, three activities without dates, and two versions that show it all.
func orderStore(t *testing.T) (*Store, string, string) {
	t.Helper()
	db := NewStore()
	for _, start := range []string{"2021", "2018", "2015"} {
		seed(t, db, "experiences", "role", "Job "+start, "org", "Acme", "date_start", start, "date_end", start)
	}
	for i, b := range []string{"a", "b", "c", "x", "y"} {
		owner := "1"
		if i > 2 {
			owner = "2"
		}
		seed(t, db, "bullets", "body", b, "experience_id", owner, "education_id", "", "pos", []string{"0", "1", "2", "0", "1"}[i])
	}
	for i, n := range []string{"0", "1", "2"} {
		seed(t, db, "skills", "name", []string{"Go", "SQL", "Welding"}[i], "pos", n)
		seed(t, db, "activities", "title", []string{"Chess", "Choir", "Rowing"}[i], "pos", n)
	}
	save := func(name string) string {
		t.Helper()
		mustAsk(t, db, "POST", "/saved", "name="+name, 303)
		return db.Resumes[len(db.Resumes)-1]["id"]
	}
	return db, save("One"), save("Two")
}

func reorder(t *testing.T, db *Store, rid, table, ids string) {
	t.Helper()
	mustAsk(t, db, "POST", "/entries/"+table+"/reorder", "ids="+strings.ReplaceAll(ids, ",", "%2C")+"&resume="+rid, 204)
}

// reload writes the document out and reads it back, as a page load does.
func reload(t *testing.T, db *Store) *Store {
	t.Helper()
	again, err := LoadStore(db.Dump())
	if err != nil {
		t.Fatal(err)
	}
	return again
}

// printed is what a resume puts on the page, in order.
func printed(t *testing.T, db *Store, rid string) *ResumeData {
	t.Helper()
	d, err := Load(db, rid)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func roles(d *ResumeData) []string {
	var out []string
	for _, j := range d.Jobs {
		out = append(out, j.Role)
	}
	return out
}

func wantList(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func TestADragWithAVersionOpenLandsInItOnly(t *testing.T) {
	db, one, two := orderStore(t)
	full, other, before := printed(t, db, ""), printed(t, db, two), take(db)

	reorder(t, db, one, "experiences", "3,1,2")
	reorder(t, db, one, "skills", "3,2,1")
	reorder(t, db, one, "activities", "2,3,1")
	reorder(t, db, one, "bullets", "3,1,2") // the bullet points of the first job alone

	d := printed(t, db, one)
	wantList(t, "jobs", roles(d), "Job 2015", "Job 2021", "Job 2018")
	wantList(t, "skills", d.Skills, "Welding", "SQL", "Go")
	wantList(t, "bullets of the job they moved in", d.Jobs[1].Bullets, "c", "a", "b")
	wantList(t, "bullets of another job", d.Jobs[2].Bullets, "x", "y")
	if d.Activities[0].Title != "Choir" {
		t.Errorf("activities: %v", d.Activities)
	}
	untouched(t, before, take(db), one)
	if !reflect.DeepEqual(full, printed(t, db, "")) {
		t.Error("a drag in a version changed the full list")
	}
	if !reflect.DeepEqual(other, printed(t, db, two)) {
		t.Error("a drag in a version changed another version")
	}
	if html := mustAsk(t, db, "GET", "/?resume="+one+"&tab=skills", "", 200); strings.Index(html, "Welding") > strings.Index(html, "SQL") {
		t.Error("the editor does not show the order of the open version")
	}
}

func TestADragInTheFullListLandsInNoVersion(t *testing.T) {
	db, one, _ := orderStore(t)
	before := printed(t, db, one)
	reorder(t, db, "", "experiences", "3,1,2")
	reorder(t, db, "", "skills", "3,2,1")
	reorder(t, db, "", "activities", "3,2,1")
	reorder(t, db, "", "bullets", "3,1,2")
	wantList(t, "jobs of the full list", roles(printed(t, db, "")), "Job 2015", "Job 2021", "Job 2018")
	if !reflect.DeepEqual(before, printed(t, db, one)) {
		t.Error("a drag in the full list changed a saved version")
	}
	// a new version starts from the full list as it is now
	mustAsk(t, db, "POST", "/saved", "name=Three", 303)
	if !reflect.DeepEqual(printed(t, db, ""), printed(t, db, "3")) {
		t.Error("a new version does not start in the order of the full list")
	}
}

func TestACopyOfAVersionKeepsItsOrder(t *testing.T) {
	db, one, _ := orderStore(t)
	reorder(t, db, one, "experiences", "3,1,2")
	reorder(t, db, one, "skills", "3,2,1")
	mustAsk(t, db, "POST", "/saved", "name=Copy&resume="+one, 303)
	if !reflect.DeepEqual(printed(t, db, one), printed(t, db, "3")) {
		t.Error("the copy prints in another order")
	}
}

func TestAnAddedOrDeletedEntryKeepsTheOrderOfAVersion(t *testing.T) {
	db, one, two := orderStore(t)
	reorder(t, db, one, "experiences", "3,1,2")
	reorder(t, db, one, "skills", "3,2,1")
	mustAsk(t, db, "POST", "/entries/skills", "name=Excel&resume="+one, 204)
	mustAsk(t, db, "POST", "/entries/skills/2/delete", "resume="+one, 204)
	wantList(t, "skills", printed(t, db, one).Skills, "Welding", "Go", "Excel")
	for _, v := range []string{one, two} {
		if slices.Contains(splitList(db.row("resumes", v)[orderColumn("skills")]), "2") {
			t.Errorf("version %s still lists a deleted skill", v)
		}
	}
	// a version nobody dragged a job in still reads newest first
	mustAsk(t, db, "POST", "/entries/experiences", "role=New&org=Acme&date_start_y=2023&date_end_y=2024&resume="+two, 204)
	wantList(t, "jobs", roles(printed(t, db, two)), "New", "Job 2021", "Job 2018", "Job 2015")
}

// A document written before versions kept an order prints every version as it did: in the order
// of the full list. After that the versions stand on their own.
func TestAnOlderDocumentKeepsThePrintedOrder(t *testing.T) {
	db, one, two := orderStore(t)
	reorder(t, db, "", "experiences", "2,3,1")
	reorder(t, db, "", "skills", "2,1,3")
	reorder(t, db, "", "bullets", "2,1,3")
	for _, v := range db.Resumes {
		delete(v, manualKey)
		for _, c := range orderColumns() {
			delete(v, c)
		}
	}
	db = reload(t, db)
	for _, v := range []string{one, two} {
		if !reflect.DeepEqual(printed(t, db, ""), printed(t, db, v)) {
			t.Errorf("version %s prints in another order than before", v)
		}
	}
	was := printed(t, db, one)
	reorder(t, db, "", "skills", "3,2,1")
	again := reload(t, db)
	if !reflect.DeepEqual(was, printed(t, again, one)) {
		t.Error("a version followed the full list after a reload")
	}
	if string(again.Dump()) != string(db.Dump()) {
		t.Error("loading the document again changed it")
	}
}

func TestADamagedOrderIsMadeWhole(t *testing.T) {
	db, one, _ := orderStore(t)
	db.row("resumes", one)[orderColumn("skills")] = "3,99,3,,x"
	db = reload(t, db)
	if got := db.row("resumes", one)[orderColumn("skills")]; got != "3,1,2" {
		t.Errorf("order of the skills is %q", got)
	}
	wantList(t, "skills", printed(t, db, one).Skills, "Welding", "Go", "SQL")
	mustAsk(t, db, "POST", "/entries/skills/reorder", "ids=1&resume=77", 404)
}
