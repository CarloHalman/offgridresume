package resume

import (
	"net/url"
	"strings"
	"testing"
)

// form builds a urlencoded body from key and value pairs.
func form(kv ...string) string {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Add(kv[i], kv[i+1])
	}
	return v.Encode()
}

// A job carries a text beside its bullets, and a year alone is a date. Ticking Current posts
// no end date, because the browser does not post a disabled control, so the stored end is empty.
func TestJobFormStoresTextYearAndCurrent(t *testing.T) {
	db := NewStore()
	w := ask(db, "POST", "/entries/experiences", form("role", "Operator", "org", "Kornelis",
		"body", "Two machines on the evening shift.", "date_start_y", "2023", "is_current", "1"))
	if w.Code != 204 {
		t.Fatalf("add a job: %d %s", w.Code, w.Text())
	}
	job := db.table("experiences")[0]
	if job["body"] != "Two machines on the evening shift." || job["date_start"] != "2023" ||
		job["is_current"] != "1" || job["date_end"] != "" {
		t.Fatalf("job stored as %v", job)
	}
	w = ask(db, "POST", "/entries/experiences", form("id", job["id"], "role", "Operator",
		"org", "Kornelis", "date_start_y", "2023", "date_start_m", "09",
		"date_end_y", "2025", "date_end_m", "02"))
	if w.Code != 204 {
		t.Fatalf("edit the job: %d %s", w.Code, w.Text())
	}
	job = db.table("experiences")[0]
	if job["date_start"] != "2023-09" || job["date_end"] != "2025-02" || job["is_current"] != "0" {
		t.Fatalf("job after edit %v", job)
	}
}

// The job dialog leads with the role and draws the date line once, with the tick named for a job.
func TestJobDialogOrderAndDateLine(t *testing.T) {
	db := NewStore()
	html := ask(db, "GET", "/?tab=experiences", "").Text()
	add := html[strings.Index(html, `id="add-experiences"`):]
	add = add[:strings.Index(add, "</dialog>")]
	role, org := strings.Index(add, `name="role"`), strings.Index(add, `name="org"`)
	if role < 0 || org < 0 || role > org {
		t.Fatalf("role must come above employer: role at %d, org at %d", role, org)
	}
	if strings.Count(add, `class="dateline"`) != 1 || !strings.Contains(add, "Current job") ||
		!strings.Contains(add, `name="body"`) {
		t.Fatalf("the add dialog lacks the date line or the text:\n%s", add)
	}
}

// A study mirrors a job: the programme leads, and the date line and the text are the same.
func TestStudyDialog(t *testing.T) {
	db := NewStore()
	ask(db, "POST", "/entries/education", form("program", "Industrial engineering",
		"institution", "A University", "body", "Core subjects and projects.", "is_current", "1"))
	st := db.table("education")[0]
	if st["body"] != "Core subjects and projects." || st["is_current"] != "1" {
		t.Fatalf("study stored as %v", st)
	}
	html := ask(db, "GET", "/?tab=education", "").Text()
	add := html[strings.Index(html, `id="add-education"`):]
	add = add[:strings.Index(add, "</dialog>")]
	if strings.Index(add, `name="program"`) > strings.Index(add, `name="institution"`) ||
		!strings.Contains(add, "Current study") || strings.Count(add, `class="dateline"`) != 1 {
		t.Fatalf("the study dialog does not mirror the job dialog:\n%s", add)
	}
}
