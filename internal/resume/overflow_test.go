package resume

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
)

func railResume(skills int) *ResumeData {
	d := &ResumeData{Name: "Test Person", Lang: "en"}
	for i := 1; i <= skills; i++ {
		d.Skills = append(d.Skills, fmt.Sprintf("Skill number %d", i))
	}
	return d
}

// A side column list longer than the page loses its tail below the foot of the page. The
// renderer says which items those were, and does not change the layout to make room.
func TestRailOverflowIsReported(t *testing.T) {
	_, unfit, err := renderReport(railResume(120), "double")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(unfit, "Skill number 120") {
		t.Errorf("the last skill is below the page but was not reported: %q", unfit)
	}
	if slices.Contains(unfit, "Skill number 1") {
		t.Errorf("the first skill fits and must not be reported: %q", unfit)
	}
	if len(unfit) < 5 || len(unfit) > 100 {
		t.Errorf("implausible number of unfit items: %d", len(unfit))
	}
}

func TestRailThatFitsReportsNothing(t *testing.T) {
	for _, key := range []string{"double", "single", "ats"} {
		_, unfit, err := renderReport(railResume(8), key)
		if err != nil || len(unfit) != 0 {
			t.Errorf("%s: err %v, unfit %q", key, err, unfit)
		}
	}
	// the other two templates flow onto a new page, so they never lose an item
	for _, key := range []string{"single", "ats"} {
		if _, unfit, _ := renderReport(railResume(300), key); len(unfit) != 0 {
			t.Errorf("%s reported %d unfit items", key, len(unfit))
		}
	}
}

// The editor asks for the report on a route of its own, a JSON list that is empty when
// everything fit.
func TestOverflowRoute(t *testing.T) {
	db := fixture(t)
	w := ask(db, "GET", "/pdf/overflow", "")
	var got []string
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got) != 0 {
		t.Fatalf("the fixture fits: code %d, body %q", w.Code, w.Body.String())
	}
	for i := 0; i < 120; i++ {
		seed(t, db, "skills", "name", fmt.Sprintf("Extra skill %d", i))
	}
	if err := setSetting(db, "default_template", "double"); err != nil {
		t.Fatal(err)
	}
	w = ask(db, "GET", "/pdf/overflow", "")
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got) == 0 {
		t.Fatalf("120 more skills must overflow: code %d, body %q", w.Code, w.Body.String())
	}
	if w = ask(db, "GET", "/saved/nope/pdf/overflow", ""); w.Code == 200 {
		t.Error("an unknown version answered 200")
	}
}
