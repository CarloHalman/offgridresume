package resume

import (
	"strings"
	"testing"
)

// entryHTML is the form of one entry as the editor draws it: from its opening tag to the next
// entry's, which holds everything the form and its bullet points carry.
func entryHTML(t *testing.T, db *Store, table, id string) string {
	t.Helper()
	html := ask(db, "GET", "/?tab="+table, "").Text()
	start := strings.Index(html, `class="entry" data-table="`+table+`" data-id="`+id+`"`)
	if start < 0 {
		t.Fatalf("no form for %s %s", table, id)
	}
	rest := html[start+10:]
	if end := strings.Index(rest, `class="entry" data-table=`); end >= 0 {
		rest = rest[:end]
	}
	return rest
}

// Ticking Current used to disable the end date, and a disabled control is not posted, so the
// stored end date was emptied for good. The end date is now only hidden: it is posted like any
// other value and kept, and the page still does not print it for a current entry.
func TestCurrentKeepsTheEndDate(t *testing.T) {
	for _, c := range []struct{ table, fields, tick string }{
		{"experiences", form("role", "Operator", "org", "Kornelis"), "Current job"},
		{"education", form("program", "Engineering", "institution", "A University"), "Current study"},
		{"activities", form("title", "Board"), "Current"},
	} {
		db := NewStore()
		ask(db, "POST", "/entries/"+c.table, c.fields+"&"+form("date_start_y", "2020",
			"date_end_y", "2022", "date_end_m", "05", "is_current", "1"))
		row := db.table(c.table)[0]
		if row["date_end"] != "2022-05" || row["is_current"] != "1" {
			t.Fatalf("%s: a current entry lost its end date: %v", c.table, row)
		}
		html := entryHTML(t, db, c.table, row["id"])
		line := html[strings.Index(html, `class="dateline"`):]
		line = line[:strings.Index(line, "</label>")]
		if strings.Contains(line, "disabled") || !strings.Contains(line, `value="2022"`) ||
			!strings.Contains(line, `<div class="f" hidden>`) {
			t.Fatalf("%s: a current entry must draw its end date hidden, not disabled:\n%s", c.table, line)
		}
		// unticked, the end date is drawn shown and the same values stand in it
		ask(db, "POST", "/entries/"+c.table, "id="+row["id"]+"&"+c.fields+"&"+form("date_start_y", "2020",
			"date_end_y", "2022", "date_end_m", "05"))
		line = entryHTML(t, db, c.table, row["id"])
		if strings.Contains(line[strings.Index(line, `class="dateline"`):], `<div class="f" hidden>`) {
			t.Fatalf("%s: an entry that is not current must show its end date", c.table)
		}
	}

	// the resume prints a current job from its start to the present and never its end date
	db := NewStore()
	ask(db, "POST", "/entries/experiences", form("role", "Operator", "org", "Kornelis",
		"date_start_y", "2020", "date_end_y", "2022", "date_end_m", "05", "is_current", "1"))
	job := mustLoad(t, db, "").Jobs[0]
	if job.End != "" || strings.Contains(job.Dates, "2022") {
		t.Fatalf("a current job printed its end date: %+v", job)
	}
}

// ownLines is what a resume prints from the own fields, in order.
func ownLines(t *testing.T, db *Store, id string) string {
	t.Helper()
	return strings.Join(mustLoad(t, db, id).ExtraLines, "|")
}

// The eye of an own field belongs to the version open in the editor, like the eye of a personal
// detail: hiding it there leaves the full list and the other versions showing it.
func TestOwnFieldEyesArePerVersion(t *testing.T) {
	db := NewStore()
	mustAsk(t, db, "POST", "/entries/extra_lines", form("label", "Licence", "value", "B"), 204)
	mustAsk(t, db, "POST", "/entries/extra_lines", form("label", "Nationality", "value", "Dutch"), 204)
	mustAsk(t, db, "POST", "/saved", form("name", "One"), 303)
	mustAsk(t, db, "POST", "/saved", form("name", "Two"), 303)
	a, b := db.Resumes[0]["id"], db.Resumes[1]["id"]
	licence := db.table("extra_lines")[0]["id"]

	mustAsk(t, db, "POST", "/entries/extra_lines/"+licence+"/visible", form("resume", a), 204)
	for id, want := range map[string]string{a: "Dutch", b: "B|Dutch", "": "B|Dutch"} {
		if got := ownLines(t, db, id); got != want {
			t.Errorf("resume %q prints own fields %q, want %q", id, got, want)
		}
	}
	if db.row("extra_lines", licence)["archived"] == "1" {
		t.Error("hiding in a version hid the own field in the full list")
	}
	// the editor draws the eye of the version open in it, and of no other
	grey := func(id string) bool {
		page := mustAsk(t, db, "GET", "/saved/"+id+"?tab=profile", "", 200)
		i := strings.Index(page, `data-id="`+licence+`"`)
		return strings.Contains(page[i-40:i], " off")
	}
	if !grey(a) || grey(b) {
		t.Errorf("the own field must be greyed in the version that hides it (%v) and in no other (%v)", grey(a), grey(b))
	}
	// a field added later shows everywhere, and showing it again in a version puts it back
	mustAsk(t, db, "POST", "/entries/extra_lines", form("label", "Pronouns", "value", "she"), 204)
	if got := ownLines(t, db, a); got != "Dutch|she" {
		t.Errorf("a field added later prints %q in the version that hides another", got)
	}
	mustAsk(t, db, "POST", "/entries/extra_lines/"+licence+"/visible", form("resume", a, "on", "1"), 204)
	if got := ownLines(t, db, a); got != "B|Dutch|she" {
		t.Errorf("showing the field again printed %q", got)
	}
	// a version saved from the full list starts from it, a copy of a version takes its list
	mustAsk(t, db, "POST", "/entries/extra_lines/"+licence+"/visible", form("resume", a), 204)
	mustAsk(t, db, "POST", "/saved", form("name", "Copy", "resume", a), 303)
	if got := ownLines(t, db, db.Resumes[len(db.Resumes)-1]["id"]); got != "Dutch|she" {
		t.Errorf("a copy prints %q", got)
	}
	mustAsk(t, db, "POST", "/entries/extra_lines/"+licence+"/visible", form(), 204)
	mustAsk(t, db, "POST", "/saved", form("name", "From the full list"), 303)
	if got := ownLines(t, db, db.Resumes[len(db.Resumes)-1]["id"]); got != "Dutch|she" {
		t.Errorf("a version saved from the full list prints %q", got)
	}
	// deleting a field takes it out of every list that names it
	mustAsk(t, db, "POST", "/entries/extra_lines/"+licence+"/delete", "", 204)
	for _, r := range db.Resumes {
		for _, id := range strings.Split(r["hidden_own"], ",") {
			if id == licence {
				t.Errorf("version %s still lists the deleted field", r["id"])
			}
		}
	}
}

// A version written before own fields were kept per version printed the own fields the full
// list shows. It loads with the same fields hidden, so nothing it printed changes.
func TestOwnFieldsOfAnOlderVersionLoadWhole(t *testing.T) {
	db := NewStore()
	mustAsk(t, db, "POST", "/entries/extra_lines", form("label", "Licence", "value", "B"), 204)
	mustAsk(t, db, "POST", "/entries/extra_lines", form("label", "Nationality", "value", "Dutch"), 204)
	mustAsk(t, db, "POST", "/entries/extra_lines/1/visible", form(), 204)
	mustAsk(t, db, "POST", "/saved", form("name", "Old"), 303)
	delete(db.Resumes[0], "hidden_own")

	loaded, err := LoadStore(db.Dump())
	if err != nil {
		t.Fatal(err)
	}
	if got := ownLines(t, loaded, db.Resumes[0]["id"]); got != "Dutch" {
		t.Errorf("an older version prints own fields %q, want Dutch", got)
	}
	if got := ownLines(t, loaded, ""); got != "Dutch" {
		t.Errorf("the full list prints %q", got)
	}
	if len(loaded.table("extra_lines")) != 2 || loaded.table("extra_lines")[0]["value"] != "B" {
		t.Errorf("an own field was lost on loading: %v", loaded.table("extra_lines"))
	}
}
