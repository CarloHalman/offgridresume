package resume

import (
	"encoding/json"
	"strings"
	"testing"
)

// headlineDoc is a format 4 document as it was written while the headline still sat in the
// personal details: two profile texts, three versions and a headline in the profile.
func headlineDoc(t *testing.T, hidden map[string]string) []byte {
	t.Helper()
	doc := map[string]any{
		"format": 4,
		"profile": map[string]string{"id": "1", "full_name": "Ada Example", "headline": "Fitter",
			"hidden": hidden[""]},
		"tables": map[string]any{
			"descriptions": []map[string]string{
				{"id": "1", "label": "Main", "body": "Hands on.", "pos": "0", "archived": "0"},
				{"id": "2", "label": "Other", "body": "Careful.", "pos": "1", "archived": "1"},
			},
		},
		"resumes": []map[string]string{
			{"id": "1", "job_title": "A", "template": "double", "hidden": hidden["1"]},
			{"id": "2", "job_title": "B", "template": "double", "hidden": hidden["2"]},
			{"id": "3", "job_title": "C", "template": "double", "hidden": hidden["3"]},
		},
		"resume_items": []map[string]string{
			{"resume_id": "1", "kind": "descriptions", "item_id": "1"},
			{"resume_id": "2", "kind": "descriptions", "item_id": "2"},
		},
		"settings": map[string]string{},
		"seq":      map[string]int{"descriptions": 3, "resumes": 4},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func headlineOf(t *testing.T, db *Store, id string) string {
	t.Helper()
	return mustLoad(t, db, id).Headline
}

// A document that held the headline in the personal details gives it to every profile text,
// the one a resume shows and the ones it does not, and every resume prints what it printed.
func TestHeadlineMovesIntoEveryProfileText(t *testing.T) {
	db, err := LoadStore(headlineDoc(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := db.Profile["headline"]; ok {
		t.Error("the profile still holds a headline")
	}
	for _, r := range db.table("descriptions") {
		if r["headline"] != "Fitter" {
			t.Errorf("text %s headline = %q, want Fitter", r["id"], r["headline"])
		}
	}
	// the full list shows text 1, version 1 shows text 1, version 2 text 2, version 3 none
	for id, want := range map[string]string{"": "Fitter", "1": "Fitter", "2": "Fitter", "3": ""} {
		if got := headlineOf(t, db, id); got != want {
			t.Errorf("resume %q prints headline %q, want %q", id, got, want)
		}
	}
	// a second load changes nothing, and a text typed over stays as typed
	db.row("descriptions", "2")["headline"] = "Welder"
	again, err := LoadStore(db.Dump())
	if err != nil {
		t.Fatal(err)
	}
	if got := headlineOf(t, again, "2"); got != "Welder" {
		t.Errorf("a second load turned the headline of version 2 into %q", got)
	}
	if len(again.table("descriptions")) != 2 {
		t.Errorf("a second load holds %d texts, want 2", len(again.table("descriptions")))
	}
}

// A version that hid the headline with its eye keeps printing none: where the text is shared
// with a version that shows it, the hiding one moves to a copy of the text with no headline.
func TestHiddenHeadlineStaysHidden(t *testing.T) {
	// the full list and version 2 hide it, and version 1 shows it on the text the full list shows;
	// version 2 is the only one on text 2
	db, err := LoadStore(headlineDoc(t, map[string]string{"": "headline", "2": "headline,phone"}))
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"": "", "1": "Fitter", "2": "", "3": ""} {
		if got := headlineOf(t, db, id); got != want {
			t.Errorf("resume %q prints headline %q, want %q", id, got, want)
		}
	}
	if len(db.table("descriptions")) != 3 {
		t.Fatalf("%d texts, want the two and one copy", len(db.table("descriptions")))
	}
	for _, r := range db.Resumes {
		if profileHidden(r, "headline") {
			t.Errorf("version %s still lists the headline as hidden", r["id"])
		}
	}
	if profileHidden(db.Profile, "headline") {
		t.Error("the full list still lists the headline as hidden")
	}
	if got := db.row("resumes", "2")["hidden"]; got != "phone" {
		t.Errorf("version 2 hides %q, want phone only", got)
	}
	// what each resume prints besides the headline is unchanged
	for id, want := range map[string]string{"": "Hands on.", "1": "Hands on.", "2": "Careful.", "3": ""} {
		if got := mustLoad(t, db, id).Profile; got != want {
			t.Errorf("resume %q prints the text %q, want %q", id, got, want)
		}
	}
	// loading again adds nothing
	again, err := LoadStore(db.Dump())
	if err != nil {
		t.Fatal(err)
	}
	if len(again.table("descriptions")) != 3 {
		t.Errorf("a second load holds %d texts, want 3", len(again.table("descriptions")))
	}
}

// With no profile text there is nothing to carry the headline, so it stays in the document
// unseen, and a resume that shows no text prints none.
func TestHeadlineWithNoProfileText(t *testing.T) {
	var doc map[string]any
	if err := json.Unmarshal(headlineDoc(t, nil), &doc); err != nil {
		t.Fatal(err)
	}
	doc["tables"].(map[string]any)["descriptions"] = []map[string]string{}
	raw2, _ := json.Marshal(doc)
	db, err := LoadStore(raw2)
	if err != nil {
		t.Fatal(err)
	}
	if db.Profile["headline"] != "Fitter" {
		t.Errorf("the headline was dropped with no text to take it: %q", db.Profile["headline"])
	}
	if got := headlineOf(t, db, ""); got != "" {
		t.Errorf("a resume with no profile text prints headline %q", got)
	}
}

// Each profile text has a headline box above its text, the personal details have none, and a
// version prints the headline of the text it shows, in all three templates and in the
// JSON Resume copy.
func TestHeadlineBelongsToTheProfileText(t *testing.T) {
	db := NewStore()
	mustAsk(t, db, "POST", "/profile", form("full_name", "Ada Example"), 303)
	mustAsk(t, db, "POST", "/entries/descriptions", form("label", "Shop", "headline", " Fitter ", "body", "Hands on."), 204)
	mustAsk(t, db, "POST", "/entries/descriptions", form("label", "Office", "headline", "Planner", "body", "Careful."), 204)
	shop, office := db.table("descriptions")[0]["id"], db.table("descriptions")[1]["id"]
	if db.row("descriptions", shop)["headline"] != "Fitter" {
		t.Errorf("the headline was stored as %q, want it trimmed", db.row("descriptions", shop)["headline"])
	}
	mustAsk(t, db, "POST", "/saved", form("name", "One"), 303)
	mustAsk(t, db, "POST", "/saved", form("name", "Two"), 303)
	one, two := db.Resumes[0]["id"], db.Resumes[1]["id"]
	mustAsk(t, db, "POST", "/entries/descriptions/"+office+"/visible", form("on", "1", "resume", two), 204)

	page := mustAsk(t, db, "GET", "/?tab=profile", "", 200)
	if strings.Contains(page, `name="headline"`) || strings.Contains(page, `data-field="headline"`) {
		t.Error("the personal details still have a headline")
	}
	page = mustAsk(t, db, "GET", "/?tab=descriptions", "", 200)
	if h, l := strings.Count(page, `name="headline"`), strings.Count(page, `name="label"`); h != l || h < 2 {
		t.Errorf("the profile texts page has %d headline boxes and %d label boxes, want one each per text", h, l)
	}
	if a, b, c := strings.Index(page, `name="label"`), strings.Index(page, `name="headline"`), strings.Index(page, `name="body"`); !(a < b && b < c) {
		t.Error("the headline box is not between the label and the text")
	}

	for _, key := range []string{"double", "single", "ats"} {
		for id, want := range map[string]string{one: "Fitter", two: "Planner"} {
			d := mustLoad(t, db, id)
			if d.Headline != want {
				t.Fatalf("version %s loads headline %q, want %q", id, d.Headline, want)
			}
			_, cells := renderData(t, d, key)
			if indexLike(cells, want) < 0 {
				t.Errorf("%s: version %s does not print %q in %q", key, id, want, cells)
			}
			other := map[string]string{"Fitter": "Planner", "Planner": "Fitter"}[want]
			if indexLike(cells, other) >= 0 {
				t.Errorf("%s: version %s prints the other headline %q", key, id, other)
			}
		}
	}
	var out struct {
		Basics map[string]any `json:"basics"`
	}
	if err := json.Unmarshal(jsonResume(mustLoad(t, db, two)), &out); err != nil {
		t.Fatal(err)
	}
	if out.Basics["label"] != "Planner" {
		t.Errorf("the JSON Resume label is %v, want Planner", out.Basics["label"])
	}

	// hiding the shown text leaves the version with no headline
	mustAsk(t, db, "POST", "/entries/descriptions/"+office+"/visible", form("resume", two), 204)
	if got := headlineOf(t, db, two); got != "" {
		t.Errorf("a version that shows no text prints headline %q", got)
	}
}
