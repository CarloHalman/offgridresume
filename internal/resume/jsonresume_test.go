package resume

import (
	"encoding/json"
	"reflect"
	"testing"
)

// The format 3 fields reach the structured copy where JSON Resume has a place for them: a
// job's text as its summary, a study's bullets as its courses, and an activity with a role,
// an organisation or dates as volunteer work. An activity with only a title and text stays an
// interest, as before.
func TestJSONResumeCarriesFormat3Fields(t *testing.T) {
	db := NewStore()
	job := seed(t, db, "experiences", "org", "Acme", "role", "Fitter", "date_start", "2019",
		"is_current", "1", "body", "Kept the line running.")
	seed(t, db, "bullets", "experience_id", job, "body", "Fitted things.")
	study := seed(t, db, "education", "institution", "ROC Midden", "program", "Mechatronics",
		"date_start", "2022-09", "date_end", "2026", "body", "Projects and subjects.")
	seed(t, db, "bullets", "education_id", study, "body", "Built a sorting robot.")
	seed(t, db, "activities", "title", "Football club", "role", "Youth trainer", "org", "VV Example",
		"date_start", "2020", "is_current", "1", "body", "Two teams.")
	seed(t, db, "activities", "title", "Chess", "body", "Club evenings.")

	d, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Work      []map[string]any `json:"work"`
		Education []map[string]any `json:"education"`
		Volunteer []map[string]any `json:"volunteer"`
		Interests []map[string]any `json:"interests"`
	}
	if err := json.Unmarshal(jsonResume(d), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Work) != 1 || got.Work[0]["summary"] != "Kept the line running." ||
		!reflect.DeepEqual(got.Work[0]["highlights"], []any{"Fitted things."}) {
		t.Errorf("work = %v", got.Work)
	}
	if len(got.Education) != 1 || got.Education[0]["endDate"] != "2026" ||
		!reflect.DeepEqual(got.Education[0]["courses"], []any{"Built a sorting robot."}) {
		t.Errorf("education = %v", got.Education)
	}
	want := map[string]any{"position": "Youth trainer", "organization": "VV Example",
		"startDate": "2020", "summary": "Two teams."}
	if len(got.Volunteer) != 1 || !reflect.DeepEqual(got.Volunteer[0], want) {
		t.Errorf("volunteer = %v, want [%v]", got.Volunteer, want)
	}
	if len(got.Interests) != 1 || got.Interests[0]["name"] != "Chess: Club evenings." {
		t.Errorf("interests = %v", got.Interests)
	}
}
