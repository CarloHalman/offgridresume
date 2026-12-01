package resume

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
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

// newForm is the form a new entry of one section starts from, as the editor draws it under the
// list when the plus is pressed.
func newForm(t *testing.T, html, table string) string {
	t.Helper()
	i := strings.Index(html, `id="new-`+table+`"`)
	if i < 0 {
		t.Fatalf("no form for a new entry of %s", table)
	}
	return html[i : i+strings.Index(html[i:], "</template>")]
}

// The job form leads with the role and draws the date line once, with the tick named for a job.
func TestJobDialogOrderAndDateLine(t *testing.T) {
	db := NewStore()
	html := ask(db, "GET", "/?tab=experiences", "").Text()
	add := newForm(t, html, "experiences")
	role, org := strings.Index(add, `name="role"`), strings.Index(add, `name="org"`)
	if role < 0 || org < 0 || role > org {
		t.Fatalf("role must come above employer: role at %d, org at %d", role, org)
	}
	if strings.Count(add, `class="dateline"`) != 1 || !strings.Contains(add, "Current job") ||
		!strings.Contains(add, `name="body"`) {
		t.Fatalf("the form lacks the date line or the text:\n%s", add)
	}
}

// A study mirrors a job: the programme leads, and it has bullet points of its own under its form.
func TestStudyDialogAndFoldout(t *testing.T) {
	db := NewStore()
	ask(db, "POST", "/entries/education", form("program", "Industrial engineering",
		"institution", "A University", "body", "Core subjects and projects.", "is_current", "1"))
	st := db.table("education")[0]
	if st["body"] != "Core subjects and projects." || st["is_current"] != "1" {
		t.Fatalf("study stored as %v", st)
	}
	html := ask(db, "GET", "/?tab=education", "").Text()
	add := newForm(t, html, "education")
	if strings.Index(add, `name="program"`) > strings.Index(add, `name="institution"`) ||
		!strings.Contains(add, "Current study") || strings.Count(add, `class="dateline"`) != 1 {
		t.Fatalf("the study form does not mirror the job form:\n%s", add)
	}
	if !strings.Contains(html, `id="fold-education-`+st["id"]+`"`) || !strings.Contains(html, `data-parent="education"`) {
		t.Fatal("a study has no bullet points under its form")
	}
}

// A bullet point belongs to a job or to a study, never both, and blank stays blank.
func TestStudyBulletsBelongToTheirStudy(t *testing.T) {
	db := NewStore()
	ask(db, "POST", "/entries/experiences", form("role", "Operator", "org", "Kornelis"))
	ask(db, "POST", "/entries/education", form("program", "Industrial engineering", "institution", "A University"))
	job, study := db.table("experiences")[0]["id"], db.table("education")[0]["id"]
	if w := ask(db, "POST", "/entries/bullets", form("body", "Ran two machines.", "experience_id", job)); w.Code != 204 {
		t.Fatalf("job bullet: %d %s", w.Code, w.Text())
	}
	if w := ask(db, "POST", "/entries/bullets", form("body", "Built a sorting robot.", "education_id", study)); w.Code != 204 {
		t.Fatalf("study bullet: %d %s", w.Code, w.Text())
	}
	bullets := db.table("bullets")
	if bullets[0]["experience_id"] != job || bullets[0]["education_id"] != "" ||
		bullets[1]["experience_id"] != "" || bullets[1]["education_id"] != study {
		t.Fatalf("bullets stored as %v", bullets)
	}
	data, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Jobs[0].Bullets) != 1 || data.Jobs[0].Bullets[0] != "Ran two machines." {
		t.Fatalf("job bullets: %v", data.Jobs[0].Bullets)
	}
}

// The heading control of work experience writes the bullets under the jobs and the one of
// education writes the bullets under the studies. Neither reaches the other's.
func TestTickAllKeepsJobAndStudyBulletsApart(t *testing.T) {
	db := NewStore()
	ask(db, "POST", "/entries/experiences", form("role", "Operator", "org", "Kornelis"))
	ask(db, "POST", "/entries/education", form("program", "Industrial engineering", "institution", "A University"))
	job, study := db.table("experiences")[0]["id"], db.table("education")[0]["id"]
	ask(db, "POST", "/entries/bullets", form("body", "Ran two machines.", "experience_id", job))
	ask(db, "POST", "/entries/bullets", form("body", "Built a sorting robot.", "education_id", study))
	if w := ask(db, "POST", "/entries/education/visible-all", ""); w.Code != 204 {
		t.Fatalf("untick all studies: %d", w.Code)
	}
	bullets := db.table("bullets")
	if bullets[0]["archived"] == "1" || bullets[1]["archived"] != "1" {
		t.Fatalf("unticking the studies moved a job bullet or missed a study bullet: %v", bullets)
	}
	if got := tickAllState("education", db.table("education"), bullets); got != "none" {
		t.Fatalf("education state %q, want none", got)
	}
	if got := tickAllState("experiences", db.table("experiences"), bullets); got != "all" {
		t.Fatalf("a study bullet changed the job control: %q", got)
	}
	ask(db, "POST", "/entries/bullets/visible-all", form("owner", study, "parent", "education", "on", "1"))
	if db.table("bullets")[1]["archived"] == "1" {
		t.Fatal("the fold-out control of a study did not tick its bullet")
	}
}

// Skills and languages are one entry in the rail and one screen with two lists. The old address
// of the languages list lands on that screen.
func TestSkillsAndLanguagesShareOneScreen(t *testing.T) {
	db := NewStore()
	for _, tab := range []string{"skills", "languages"} {
		html := ask(db, "GET", "/?tab="+tab, "").Text()
		if !strings.Contains(html, `data-table="skills"`) || !strings.Contains(html, `data-table="languages"`) {
			t.Fatalf("tab %s does not show both lists", tab)
		}
		if !strings.Contains(html, "<h1>Skills &amp; languages</h1>") {
			t.Fatalf("tab %s has the wrong heading", tab)
		}
	}
	html := ask(db, "GET", "/?tab=skills", "").Text()
	nav := html[strings.Index(html, `<nav aria-label="Categories">`):]
	nav = nav[:strings.Index(nav, "</nav>")]
	if strings.Contains(nav, "tab=languages") || strings.Count(nav, `href="/?tab=skills"`) != 1 {
		t.Fatalf("the rail should have one entry for both:\n%s", nav)
	}
}

// A street and a postcode are optional: the form offers them, a save with both empty leaves the
// document without the keys, and a filled one is kept.
func TestStreetAndPostcodeAreOptional(t *testing.T) {
	db := NewStore()
	html := ask(db, "GET", "/?tab=profile", "").Text()
	if !strings.Contains(html, `name="street"`) || !strings.Contains(html, `name="postcode"`) {
		t.Fatal("Personal details has no street or postcode field")
	}
	if w := ask(db, "POST", "/profile", form("full_name", "A Person", "street", "", "postcode", "")); w.Code >= 400 {
		t.Fatalf("save: %d", w.Code)
	}
	for _, c := range optionalProfileCols {
		if _, has := db.Profile[c]; has {
			t.Fatalf("an empty %s was written into the document", c)
		}
	}
	ask(db, "POST", "/profile", form("street", "Voorbeeldstraat 1", "postcode", "3511 AA"))
	if db.Profile["street"] != "Voorbeeldstraat 1" || db.Profile["postcode"] != "3511 AA" {
		t.Fatalf("address not stored: %v", db.Profile)
	}
	ask(db, "POST", "/profile", form("street", "", "postcode", ""))
	if db.Profile["street"] != "" {
		t.Fatal("a street cleared in the form stayed in the document")
	}
}

// An activity takes a role, an organisation, dates and a text, and an older one keeps its title.
func TestActivityFormStoresRoleOrgAndDates(t *testing.T) {
	db := NewStore()
	w := ask(db, "POST", "/entries/activities", form("title", "Student association", "role", "Treasurer",
		"org", "The association", "date_start_m", "09", "date_start_y", "2025", "is_current", "1",
		"body", "I keep the budget."))
	if w.Code != 204 {
		t.Fatalf("add an activity: %d %s", w.Code, w.Text())
	}
	a := db.table("activities")[0]
	if a["title"] != "Student association" || a["role"] != "Treasurer" || a["org"] != "The association" ||
		a["date_start"] != "2025-09" || a["is_current"] != "1" || a["date_end"] != "" || a["body"] != "I keep the budget." {
		t.Fatalf("activity stored as %v", a)
	}
	html := ask(db, "GET", "/?tab=activities", "").Text()
	add := newForm(t, html, "activities")
	if strings.Count(add, `class="dateline"`) != 1 || !strings.Contains(add, `name="role"`) ||
		!strings.Contains(add, `name="org"`) {
		t.Fatalf("the activity form lacks a field:\n%s", add)
	}
}

// The CV language is chosen in the Look panel and stored as its code. An unknown one is refused.
func TestCVLanguageSelector(t *testing.T) {
	db := NewStore()
	html := ask(db, "GET", "/", "").Text()
	for _, code := range cvLanguages {
		if !strings.Contains(html, `<option value="`+code+`"`) {
			t.Errorf("the Look panel does not offer %s", code)
		}
	}
	// Each name starts with the language in its own words, then the English name in brackets.
	for _, label := range []string{">English</option>", ">Nederlands (Dutch)</option>", ">Deutsch (German)</option>"} {
		if !strings.Contains(html, label) {
			t.Errorf("the Look panel does not offer %q", label)
		}
	}
	if w := ask(db, "POST", "/lang", "lang=nl"); w.Code != 204 || getSetting(db, "lang") != "nl" {
		t.Fatalf("choose Dutch: %d, setting %q", w.Code, getSetting(db, "lang"))
	}
	if !strings.Contains(ask(db, "GET", "/", "").Text(), `<option value="nl" selected>`) {
		t.Error("the Look panel does not show the chosen language")
	}
	if w := ask(db, "POST", "/lang", "lang=xx"); w.Code != 404 || getSetting(db, "lang") != "nl" {
		t.Fatalf("an unknown language: %d, setting %q", w.Code, getSetting(db, "lang"))
	}
}

// The download button gives the PDF on screen under a file name that starts as CV and the name.
func TestDownloadPDFOfWhatIsOnScreen(t *testing.T) {
	db := NewStore()
	if got := pdfName(db); got != "CV" {
		t.Fatalf("with no name the file starts as %q", got)
	}
	ask(db, "POST", "/profile", form("full_name", "Noor Hendriks"))
	if got := ask(db, "GET", "/pdf/name", "").Text(); got != "CV Noor Hendriks" {
		t.Fatalf("the file starts as %q", got)
	}
	w := ask(db, "POST", "/pdf/download", form("filename", "CV Noor Hendriks Stage"))
	if w.Code != 200 {
		t.Fatalf("download: %d %s", w.Code, w.Text())
	}
	var out struct {
		Path, PDF string
		Pages     int
	}
	if err := json.Unmarshal([]byte(w.Text()), &out); err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(out.PDF)
	if err != nil || !bytes.HasPrefix(raw, []byte("%PDF")) || out.Path != "CV Noor Hendriks Stage.pdf" || out.Pages < 1 {
		t.Fatalf("download answered %q, %d pages, %v", out.Path, out.Pages, err)
	}
	w = ask(db, "POST", "/pdf/download", form("filename", "  "))
	if !strings.Contains(w.Text(), `"CV Noor Hendriks.pdf"`) {
		t.Fatalf("a blank name falls back to the start: %s", w.Text())
	}
}

// A new document starts with street and postcode hidden, so one typed in later does not print
// until its eye is pressed. Any personal detail can be hidden and shown again.
func TestPersonalDetailsHaveAnEye(t *testing.T) {
	db := NewStore()
	ask(db, "POST", "/profile", form("full_name", "A Person", "city", "Deventer",
		"street", "Voorbeeldstraat 1", "postcode", "3511 AA", "phone", "+31 6 0000 0000"))
	d := mustLoad(t, db, "")
	if d.Street != "" || d.Postcode != "" || d.City != "Deventer" {
		t.Fatalf("a new document printed a street or postcode: %q %q", d.Street, d.Postcode)
	}
	for _, f := range []string{"street", "postcode"} {
		if w := ask(db, "POST", "/profile/visible", form("field", f, "on", "1")); w.Code != 204 {
			t.Fatalf("show %s: %d %s", f, w.Code, w.Text())
		}
	}
	if w := ask(db, "POST", "/profile/visible", form("field", "phone")); w.Code != 204 {
		t.Fatalf("hide phone: %d %s", w.Code, w.Text())
	}
	d = mustLoad(t, db, "")
	if d.Street != "Voorbeeldstraat 1" || d.Postcode != "3511 AA" || d.Phone != "" {
		t.Fatalf("after the eyes: street %q, postcode %q, phone %q", d.Street, d.Postcode, d.Phone)
	}
	if db.Profile["phone"] != "+31 6 0000 0000" {
		t.Fatal("hiding the phone number emptied it")
	}
	if w := ask(db, "POST", "/profile/visible", form("field", "bogus", "on", "1")); w.Code < 400 {
		t.Fatalf("an unknown field was accepted: %d", w.Code)
	}
	page := ask(db, "GET", "/?tab=profile", "").Text()
	if !strings.Contains(page, `<div class="fw off" data-field="phone">`) ||
		!strings.Contains(page, `<div class="fw" data-field="street">`) {
		t.Fatal("the editor does not show which personal details are hidden")
	}
}

// An own field is added while its form is typed in, so the editor is told the id it was given.
func TestAddingAnEntryNamesItsID(t *testing.T) {
	db := NewStore()
	w := ask(db, "POST", "/entries/extra_lines", form("label", "Driving licence"))
	if w.Code != 204 || w.Header().Get("Location") != "/entries/extra_lines/1" {
		t.Fatalf("add: %d, location %q", w.Code, w.Header().Get("Location"))
	}
}

// The theme moves round light, dark and the system's, and the system's is where a new visitor
// starts. The button says the mode in force.
func TestThemeMovesRoundThreeModes(t *testing.T) {
	db := NewStore()
	db.SystemTheme = "dark"
	if themeMode(db) != "system" || theme(db) != "dark" {
		t.Fatalf("a new visitor has %q in %q, want the system's dark", themeMode(db), theme(db))
	}
	for _, want := range []struct{ mode, theme string }{{"light", "light"}, {"dark", "dark"}, {"system", "dark"}} {
		mustAsk(t, db, "POST", "/theme", "", 204)
		if themeMode(db) != want.mode || theme(db) != want.theme {
			t.Fatalf("after a press: %q in %q, want %q in %q", themeMode(db), theme(db), want.mode, want.theme)
		}
	}
	if _, set := db.Settings["theme"]; set {
		t.Error("the system's mode is stored as a setting")
	}
	page := mustAsk(t, db, "GET", "/", "", 200)
	if !strings.Contains(page, `data-mode="system" title="Theme: system"`) {
		t.Error("the theme button does not say the mode in force")
	}
}
