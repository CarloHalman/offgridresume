package resume

import (
	"encoding/base64"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// A saved version is opened and worked in. Every write the editor makes while one is open names
// it, and has to land in that version and nowhere else: not on the rows, which are the full list
// and what every new version starts from, and not in any other version. A write that slipped
// into the full list instead would be silent, which is why each kind of write is checked here.

// snapshot is everything a tick or a look change could reach by mistake.
type snapshot struct {
	archived map[string]string // table/id -> archived
	items    map[string][]string
	settings map[string]string
	versions map[string]map[string]string
}

func take(db *Store) snapshot {
	s := snapshot{archived: map[string]string{}, items: map[string][]string{},
		settings: maps.Clone(db.Settings), versions: map[string]map[string]string{}}
	for _, t := range poolTables {
		for _, r := range db.table(t) {
			s.archived[t+"/"+r["id"]] = r["archived"]
		}
	}
	for _, it := range db.Items {
		s.items[it["resume_id"]] = append(s.items[it["resume_id"]], it["kind"]+":"+it["item_id"])
	}
	for id := range s.items {
		slices.Sort(s.items[id])
	}
	for _, r := range db.Resumes {
		v := maps.Clone(r)
		delete(v, "updated_at")
		s.versions[r["id"]] = v
	}
	return s
}

// untouched fails unless everything outside version `except` is as it was. The version itself
// is compared only for what the caller does not expect to change.
func untouched(t *testing.T, before, after snapshot, except string) {
	t.Helper()
	if !maps.Equal(before.archived, after.archived) {
		t.Error("a write meant for a version changed a tick of the full list")
	}
	if !maps.Equal(before.settings, after.settings) {
		t.Errorf("a write meant for a version changed the settings: %v", after.settings)
	}
	for id := range before.versions {
		if id == except {
			continue
		}
		if !slices.Equal(before.items[id], after.items[id]) || !maps.Equal(before.versions[id], after.versions[id]) {
			t.Errorf("a write meant for version %s reached version %s", except, id)
		}
	}
}

func mustAsk(t *testing.T, db *Store, method, url, body string, want int) string {
	t.Helper()
	w := ask(db, method, url, body)
	if w.Code != want {
		t.Fatalf("%s %s %s = %d, want %d (%s)", method, url, body, w.Code, want, strings.TrimSpace(w.Text()))
	}
	return w.Text()
}

func TestATickWithAVersionOpenLandsInItOnly(t *testing.T) {
	db := demo(t)
	v := db.Resumes[0]["id"]
	skill := db.Tables["skills"][0]["id"]

	before := take(db)
	mustAsk(t, db, "POST", "/entries/skills/"+skill+"/visible", form("resume", v), 204)
	if db.hasItem(v, "skills", skill) {
		t.Fatal("unticking in the version left the skill in it")
	}
	untouched(t, before, take(db), v)

	before = take(db)
	mustAsk(t, db, "POST", "/entries/skills/"+skill+"/visible", form("resume", v, "on", "1"), 204)
	if !db.hasItem(v, "skills", skill) {
		t.Fatal("ticking in the version did not put the skill in it")
	}
	untouched(t, before, take(db), v)
}

func TestTickAllWithAVersionOpenLandsInItOnly(t *testing.T) {
	db := demo(t)
	v := db.Resumes[0]["id"]
	job := db.Tables["experiences"][0]["id"]
	cases := []struct {
		name, url, body string
		kinds           []string
	}{
		{"one section", "/entries/skills/visible-all", "", []string{"skills"}},
		{"work and its bullets", "/entries/experiences/visible-all", "", []string{"experiences", "bullets"}},
		{"the bullets of one job", "/entries/bullets/visible-all", "owner=" + job + "&parent=experiences", []string{"bullets"}},
		{"every section", "/entries/visible-all", "", poolTickTables()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, on := range []string{"0", "1"} {
				before := take(db)
				body := "resume=" + v + "&on=" + on
				if c.body != "" {
					body += "&" + c.body
				}
				mustAsk(t, db, "POST", c.url, body, 204)
				untouched(t, before, take(db), v)
				for _, k := range c.kinds {
					held := len(db.ticked(v, k))
					if k == "bullets" && c.url == "/entries/experiences/visible-all" {
						// work owns the bullets of its jobs; a study's stay as they are
						held = 0
						for id := range db.ticked(v, k) {
							if db.row("bullets", id)["experience_id"] != "" {
								held++
							}
						}
					}
					if on == "0" && held != 0 && c.body == "" {
						t.Errorf("untick all left %d %s in the version", held, k)
					}
					if on == "1" && held == 0 && len(db.table(k)) > 0 {
						t.Errorf("tick all put no %s in the version", k)
					}
				}
			}
		})
	}
}

func TestALookChangeWithAVersionOpenLandsInItOnly(t *testing.T) {
	db := demo(t)
	v := db.Resumes[0]["id"]
	for _, c := range []struct{ url, body, col, want string }{
		{"/template", "key=ats", "template", "ats"},
		{"/look", "accent=115e59", "accent", "115e59"},
		{"/photo", "on=0", "show_photo", "0"},
		{"/lang", "lang=nl", "lang", "nl"},
	} {
		before := take(db)
		mustAsk(t, db, "POST", c.url, c.body+"&resume="+v, 204)
		if got := db.row("resumes", v)[c.col]; got != c.want {
			t.Errorf("%s: the version's %s is %q, want %q", c.url, c.col, got, c.want)
		}
		untouched(t, before, take(db), v)
	}
}

// An entry added while a version is open is for that version: it is ticked in it, and it is
// on the full list as every new entry is.
func TestAnEntryAddedWithAVersionOpenIsInIt(t *testing.T) {
	db := demo(t)
	v, other := db.Resumes[0]["id"], db.Resumes[1]["id"]
	mustAsk(t, db, "POST", "/entries/skills", form("name", "Forklift", "resume", v), 204)
	added := db.Tables["skills"][len(db.Tables["skills"])-1]
	if added["name"] != "Forklift" || added["archived"] != "0" {
		t.Fatalf("the entry was not added to the full list: %v", added)
	}
	if !db.hasItem(v, "skills", added["id"]) || db.hasItem(other, "skills", added["id"]) {
		t.Fatal("a new entry belongs to the open version and no other")
	}
	if got := mustLoad(t, db, v).Skills; !slices.Contains(got, "Forklift") {
		t.Fatalf("the open version does not print the new entry: %v", got)
	}
}

// The editor shows the ticks of the version that is open, and a version prints exactly what it
// holds, even a row the full list has unticked.
func TestTheEditorShowsTheOpenVersion(t *testing.T) {
	db := demo(t)
	v := db.Resumes[0]["id"]
	skills := db.Tables["skills"]
	off, on := skills[0], skills[1]
	db.dropItems(v, "skills", off["id"])
	db.addItem(v, "skills", on["id"])
	on["archived"] = "1" // unticked in the full list, ticked in the version

	html := mustAsk(t, db, "GET", "/?resume="+v+"&tab=skills", "", 200)
	list := skillList(html)
	for _, c := range []struct {
		row  map[string]string
		want bool
	}{{off, false}, {on, true}} {
		re := regexp.MustCompile(`(?s)<div class="record( off)?[^"]*" data-id="` + c.row["id"] + `"[^>]*>.*?class="eye" aria-pressed="(true|false)"`)
		m := re.FindStringSubmatch(list)
		if m == nil {
			t.Fatalf("row %s is not on the screen", c.row["id"])
		}
		if shown := m[2] == "true" && m[1] == ""; shown != c.want {
			t.Errorf("row %s shows ticked=%v, the version says %v", c.row["id"], shown, c.want)
		}
	}
	got := mustLoad(t, db, v).Skills
	if slices.Contains(got, off["name"]) || !slices.Contains(got, on["name"]) {
		t.Fatalf("the version does not print what it holds: %v", got)
	}
	for _, want := range []string{`aria-current="true"`, db.Resumes[0]["job_title"],
		`data-resume="` + v + `"`, `/saved/` + v + `/pdf`, `href="/?resume=` + v + `&amp;tab=education"`,
		`action="/saved/` + v + `/export"`, "Close this version"} {
		if !strings.Contains(html, want) {
			t.Errorf("the open version's editor lacks %q", want)
		}
	}
	if full := mustAsk(t, db, "GET", "/?tab=skills", "", 200); strings.Contains(full, `aria-current="true"`) {
		t.Error("the full list says a version is open")
	}
}

// A version that is gone is never written to and never shown: the address falls back to the
// full list and a write naming it is refused with nothing changed.
func TestAVersionThatIsGoneChangesNothing(t *testing.T) {
	db := demo(t)
	if html := mustAsk(t, db, "GET", "/?resume=9999&tab=skills", "", 200); strings.Contains(html, `aria-current="true"`) {
		t.Fatal("a version that is gone is shown as open")
	}
	before := take(db)
	for _, c := range []struct{ url, body string }{
		{"/entries/skills/1/visible", "resume=9999&on=1"},
		{"/entries/skills/visible-all", "resume=9999&on=0"},
		{"/entries/visible-all", "resume=9999&on=0"},
	} {
		if w := ask(db, "POST", c.url, c.body); w.Code != 404 {
			t.Errorf("%s = %d, want 404", c.url, w.Code)
		}
	}
	if w := ask(db, "POST", "/template", "key=ats&resume=9999"); w.Code != 400 {
		t.Errorf("a look change for a version that is gone = %d, want 400", w.Code)
	}
	untouched(t, before, take(db), "")
}

// Saving with a version open makes a copy of it: its ticks, its look, its language and order.
func TestSavingWithAVersionOpenCopiesIt(t *testing.T) {
	db := demo(t)
	v := db.Resumes[0]["id"]
	mustAsk(t, db, "POST", "/template", "key=single&resume="+v, 204)
	mustAsk(t, db, "POST", "/lang", "lang=de&resume="+v, 204)
	db.dropItems(v, "skills", db.Tables["skills"][0]["id"])
	w := ask(db, "POST", "/saved", form("name", "A copy", "resume", v))
	if w.Code != 303 || !strings.HasPrefix(w.Header().Get("Location"), "/saved/") {
		t.Fatalf("save a copy: %d %s", w.Code, w.Text())
	}
	cp := db.Resumes[len(db.Resumes)-1]
	for _, k := range []string{"template", "accent", "show_photo", "lang", "order"} {
		if cp[k] != db.row("resumes", v)[k] {
			t.Errorf("the copy's %s is %q, the version's %q", k, cp[k], db.row("resumes", v)[k])
		}
	}
	for _, s := range snapshotSections {
		if !maps.Equal(db.ticked(cp["id"], s.Table), db.ticked(v, s.Table)) {
			t.Errorf("the copy does not hold the version's %s", s.Table)
		}
	}
}

// The issue 12 steps: in a version, switch the template; the download is that template.
func TestTheDownloadIsTheVersionOnScreen(t *testing.T) {
	db := demo(t)
	v := db.Resumes[0]["id"]
	mustAsk(t, db, "POST", "/template", "key=ats&resume="+v, 204)
	html := mustAsk(t, db, "GET", "/?resume="+v, "", 200)
	if !strings.Contains(html, `<option value="ats" selected>`) {
		t.Fatal("the Look panel does not show the version's template")
	}
	var out struct{ PDF string }
	json.Unmarshal([]byte(mustAsk(t, db, "POST", "/saved/"+v+"/export", form("filename", "CV"), 200)), &out)
	got, err := base64.StdEncoding.DecodeString(out.PDF)
	if err != nil {
		t.Fatal(err)
	}
	screen := ask(db, "GET", "/saved/"+v+"/pdf", "").Body.Bytes()
	full := ask(db, "GET", "/pdf", "").Body.Bytes()
	// PDFs are never byte identical (CreationDate), but the same render is the same length
	if len(got) != len(screen) || len(got) == len(full) {
		t.Fatalf("the download (%d bytes) is not the version on screen (%d) but the full list (%d)",
			len(got), len(screen), len(full))
	}
}

func TestPlainDate(t *testing.T) {
	for in, want := range map[string]string{
		"2026-11-20 11:49:54": "20 Nov 2026", "2026-03-05 00:00:00": "5 Mar 2026", "": "", "junk": "junk",
	} {
		if got := plainDate(in); got != want {
			t.Errorf("plainDate(%q) = %q, want %q", in, got, want)
		}
	}
}

// A format 2 document with saved versions opens each version with its own ticks and look.
func TestAFormat2VersionOpensWithItsTicksAndLook(t *testing.T) {
	for _, name := range []string{"demo.json", "bigfixture.json"} {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", "format2", name))
			if err != nil {
				t.Fatal(err)
			}
			// give the second version a look of its own and an unticked skill, the way a format 2
			// user tailored one, so the two versions differ
			var doc map[string]any
			json.Unmarshal(raw, &doc)
			resumes := doc["resumes"].([]any)
			second := resumes[1].(map[string]any)
			second["template"], second["accent"], second["show_photo"] = "single", "115e59", "0"
			sid := second["id"].(string)
			items := doc["resume_items"].([]any)
			var dropped string
			for i, it := range items {
				m := it.(map[string]any)
				if m["resume_id"] == sid && m["kind"] == "skills" {
					dropped = m["item_id"].(string)
					doc["resume_items"] = append(items[:i:i], items[i+1:]...)
					break
				}
			}
			raw, _ = json.Marshal(doc)
			db, err := LoadStore(raw)
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range db.Resumes {
				id := v["id"]
				html := mustAsk(t, db, "GET", "/saved/"+id+"?tab=skills", "", 200)
				if !strings.Contains(html, `<option value="`+v["template"]+`" selected>`) {
					t.Errorf("version %s does not open with its template %s", id, v["template"])
				}
				if !strings.Contains(html, `class="swatch on" style="--sw:#`+v["accent"]+`"`) {
					t.Errorf("version %s does not open with its accent %s", id, v["accent"])
				}
				photo := `aria-checked="true"`
				if v["show_photo"] == "0" {
					photo = `aria-checked="false"`
				}
				if !strings.Contains(html, photo) {
					t.Errorf("version %s does not open with its photo answer", id)
				}
				held := db.ticked(id, "skills")
				html = skillList(html)
				for _, s := range db.Tables["skills"] {
					re := regexp.MustCompile(`<div class="record( off)?[^"]*" data-id="` + s["id"] + `"`)
					m := re.FindStringSubmatch(html)
					if m == nil {
						t.Fatalf("skill %s is not on the screen", s["id"])
					}
					if shown := m[1] == ""; shown != held[s["id"]] {
						t.Errorf("version %s shows skill %s ticked=%v, it holds %v", id, s["id"], shown, held[s["id"]])
					}
				}
			}
			if dropped == "" || db.hasItem(sid, "skills", dropped) {
				t.Fatal("the second version should have lost one skill")
			}
			d := mustLoad(t, db, sid)
			if d.ShowPhoto || d.Accent != "115e59" {
				t.Errorf("the second version renders with the wrong look: %+v", d.Accent)
			}
		})
	}
}

// A version has a unique name and a description, edited on the version and never printed.
func TestANameAndDescriptionPerVersion(t *testing.T) {
	db := demo(t)
	mustAsk(t, db, "POST", "/saved", form("name", "Stage", "description", "Summer internship, education first"), 303)
	v := db.Resumes[len(db.Resumes)-1]
	if v["description"] != "Summer internship, education first" {
		t.Fatalf("the description was not kept: %q", v["description"])
	}
	id, other := v["id"], db.Resumes[0]["job_title"]

	mustAsk(t, db, "POST", "/saved/"+id+"/edit", form("name", "Stage at the museum", "description", "Night shifts"), 204)
	if v["job_title"] != "Stage at the museum" || v["description"] != "Night shifts" {
		t.Fatalf("the edit did not land: %v", v)
	}
	// its own name in other letters is still its own; another version's is not
	mustAsk(t, db, "POST", "/saved/"+id+"/edit", form("name", "STAGE AT THE MUSEUM", "description", ""), 204)
	if w := ask(db, "POST", "/saved/"+id+"/edit", form("name", " "+other+" ")); w.Code != 400 || !strings.Contains(w.Text(), "already a version") {
		t.Errorf("a name in use: %d %s", w.Code, w.Text())
	}
	if w := ask(db, "POST", "/saved/"+id+"/edit", form("name", "  ")); w.Code != 400 {
		t.Errorf("a blank name: %d", w.Code)
	}
	if w := ask(db, "POST", "/saved/9999/edit", form("name", "x")); w.Code != 404 {
		t.Errorf("a version that is gone: %d", w.Code)
	}
	if v["job_title"] != "STAGE AT THE MUSEUM" || v["description"] != "" {
		t.Fatalf("a refused edit changed the version: %v", v)
	}

	mustAsk(t, db, "POST", "/saved/"+id+"/edit", form("name", "Museum", "description", "Night shifts only"), 204)
	html := mustAsk(t, db, "GET", "/?resume="+id, "", 200)
	if !strings.Contains(html, "Night shifts only") || !strings.Contains(html, `title="Press to rename"`) {
		t.Error("the open version does not show its description and its name to edit in place")
	}
	raw, cells := renderData(t, mustLoad(t, db, id), v["template"])
	if len(cells) == 0 {
		t.Fatal("no text in the PDF")
	}
	if strings.Contains(string(raw), "Night shifts") || strings.Contains(string(raw), "Museum") {
		t.Fatal("the name or the description is in the PDF")
	}
}

// The sidebar is the order of the CV: Personal details and the profile texts on top, then the
// other sections in the order of the open version, or of the default with none open.
func TestTheSidebarFollowsTheOrder(t *testing.T) {
	db := demo(t)
	v := db.Resumes[0]["id"]
	keys := func(tabs []tab) (all []string, moving []string) {
		for _, tb := range tabs {
			all = append(all, tb.Key)
			if tb.Move {
				moving = append(moving, tb.Key)
			}
		}
		return
	}
	all, moving := keys(railTabs(db, ""))
	if want := []string{"profile", "descriptions", "experiences", "education", "licences", "skills", "activities"}; !slices.Equal(all, want) {
		t.Fatalf("the sidebar is %v, want %v", all, want)
	}
	if want := []string{"experiences", "education", "licences", "skills", "activities"}; !slices.Equal(moving, want) {
		t.Fatalf("the sections that move are %v, want %v", moving, want)
	}

	before := take(db)
	mustAsk(t, db, "POST", "/order", form("order", "education,activities,skills,experiences,licences", "resume", v), 204)
	if got := db.row("resumes", v)["order"]; got != "education,activities,skills,languages,experiences,licences" {
		t.Fatalf("the version's order is %q", got)
	}
	after := take(db)
	delete(before.versions[v], "order")
	delete(after.versions[v], "order")
	untouched(t, before, after, v)
	all, _ = keys(railTabs(db, v))
	if want := []string{"profile", "descriptions", "education", "activities", "skills", "experiences", "licences"}; !slices.Equal(all, want) {
		t.Fatalf("the open version's sidebar is %v, want %v", all, want)
	}
	if all, _ = keys(railTabs(db, "")); all[2] != "experiences" {
		t.Fatalf("the full list took the version's order: %v", all)
	}
	if d := mustLoad(t, db, v); !slices.Equal(d.Order, []string{"education", "activities", "skills", "languages", "experiences", "licences"}) || d.PinTop != "" {
		t.Fatalf("the renderer was handed order %v, pin %q", d.Order, d.PinTop)
	}
	html := mustAsk(t, db, "GET", "/?resume="+v+"&tab=skills", "", 200)
	if i, j := strings.Index(html, `data-key="education"`), strings.Index(html, `data-key="experiences"`); i < 0 || j < i {
		t.Error("the page does not draw the sidebar in the version's order")
	}
	if strings.Contains(html, `data-key="descriptions"`) || strings.Contains(html, `data-key="profile"`) {
		t.Error("Personal details or the profile texts can be moved")
	}

	// with none open it is the default, and a new version copies it
	mustAsk(t, db, "POST", "/order", form("order", "skills,experiences"), 204)
	if got := getSetting(db, "order"); got != "skills,languages,experiences,education,licences,activities" {
		t.Fatalf("the default order is %q", got)
	}
	mustAsk(t, db, "POST", "/saved", form("name", "New one"), 303)
	if got := db.Resumes[len(db.Resumes)-1]["order"]; got != getSetting(db, "order") {
		t.Fatalf("a new version starts from %q, not the default", got)
	}
	// nothing can move above the profile, and a key that is not a section is dropped
	mustAsk(t, db, "POST", "/order", form("order", "descriptions,profile,nope,activities"), 204)
	if got := getSetting(db, "order"); got != "activities,experiences,education,licences,skills,languages" {
		t.Fatalf("the default order is %q", got)
	}
	if w := ask(db, "POST", "/order", form("order", "skills", "resume", "9999")); w.Code != 400 {
		t.Errorf("an order for a version that is gone = %d", w.Code)
	}
}

// In Double column a section keeps its column whatever the order.
func TestDoubleColumnKeepsColumns(t *testing.T) {
	db := demo(t)
	v := db.Resumes[0]["id"]
	mustAsk(t, db, "POST", "/order", form("order", "skills,activities,experiences,education,licences", "resume", v), 204)
	mustAsk(t, db, "POST", "/template", "key=double&resume="+v, 204)
	raw, _ := renderData(t, mustLoad(t, db, v), "double")
	work, skills := textX(raw, "Work experience"), textX(raw, "Key skills and strengths")
	if work < railW || skills < 0 || skills > railW {
		t.Fatalf("work experience at %.1fmm and skills at %.1fmm: a section left its column", work, skills)
	}
}

// skillList is the skills list of a page, without the languages list beside it, whose rows have
// ids of their own.
func skillList(html string) string {
	i := strings.Index(html, `<div class="sortable" data-table="skills">`)
	if i < 0 {
		return ""
	}
	html = html[i:]
	if j := strings.Index(html, `<p class="empty">`); j > 0 {
		html = html[:j]
	}
	return html
}
