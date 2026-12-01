package resume

import (
	"encoding/base64"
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

// shownTexts lists the profile texts a resume shows, by label.
func shownTexts(db *Store, id string) string {
	var out []string
	for _, r := range asTicked(db, id, "descriptions", rowsOf(db, "descriptions", byPos)) {
		if r["archived"] != "1" {
			out = append(out, r["label"])
		}
	}
	return strings.Join(out, ",")
}

// A resume prints one profile text, so showing one hides the others in that resume, the way a
// radio button does. The full list and each version choose for themselves.
func TestOnlyOneProfileTextIsShown(t *testing.T) {
	db := NewStore()
	for _, name := range []string{"One", "Two", "Three"} {
		mustAsk(t, db, "POST", "/entries/descriptions", form("label", name, "body", "Text "+name), 204)
	}
	id := map[string]string{}
	for _, r := range db.table("descriptions") {
		id[r["label"]] = r["id"]
	}
	// a text added while one is shown starts hidden: it must not change what prints
	if got := shownTexts(db, ""); got != "One" {
		t.Fatalf("after adding three texts the full list shows %q, want One", got)
	}
	mustAsk(t, db, "POST", "/entries/descriptions/"+id["Two"]+"/visible", form("on", "1"), 204)
	if got := shownTexts(db, ""); got != "Two" {
		t.Fatalf("showing Two shows %q", got)
	}
	if mustLoad(t, db, "").Profile != "Text Two" {
		t.Error("the resume does not print the text that was shown")
	}

	mustAsk(t, db, "POST", "/saved", form("name", "V"), 303)
	v := db.Resumes[0]["id"]
	mustAsk(t, db, "POST", "/entries/descriptions/"+id["Three"]+"/visible", form("on", "1", "resume", v), 204)
	if shownTexts(db, v) != "Three" || shownTexts(db, "") != "Two" {
		t.Errorf("showing Three in a version: it shows %q, the full list %q", shownTexts(db, v), shownTexts(db, ""))
	}
	// hiding the shown one leaves none, and a text added then is the one shown
	mustAsk(t, db, "POST", "/entries/descriptions/"+id["Three"]+"/visible", form("resume", v), 204)
	if shownTexts(db, v) != "" {
		t.Errorf("hiding the shown text left %q", shownTexts(db, v))
	}
	mustAsk(t, db, "POST", "/entries/descriptions", form("label", "Four", "body", "Text Four", "resume", v), 204)
	if shownTexts(db, v) != "Four" {
		t.Errorf("a text added to a version that shows none shows %q", shownTexts(db, v))
	}
	mustAsk(t, db, "POST", "/entries/descriptions", form("label", "Five", "body", "Text Five", "resume", v), 204)
	if shownTexts(db, v) != "Four" {
		t.Errorf("a text added to a version that shows one changed it to %q", shownTexts(db, v))
	}
	// showing all shows the first, and the screen offers no such button
	mustAsk(t, db, "POST", "/entries/descriptions/visible-all", form("on", "1", "resume", v), 204)
	if shownTexts(db, v) != "One" {
		t.Errorf("show all shows %q, want One", shownTexts(db, v))
	}
	page := mustAsk(t, db, "GET", "/?tab=descriptions", "", 200)
	if strings.Contains(page, `action="/entries/descriptions/visible-all"`) {
		t.Error("the Profile texts screen offers to show them all")
	}
}

// A document that shows several profile texts in one resume loads with the first of them shown
// and the others hidden, and every text is still there.
func TestSeveralShownProfileTextsLoadAsOne(t *testing.T) {
	db := NewStore()
	for _, name := range []string{"One", "Two", "Three"} {
		mustAsk(t, db, "POST", "/entries/descriptions", form("label", name, "body", "Text "+name), 204)
	}
	mustAsk(t, db, "POST", "/saved", form("name", "V"), 303)
	v := db.Resumes[0]["id"]
	for _, r := range db.table("descriptions") {
		r["archived"] = "0"
		db.addItem(v, "descriptions", r["id"])
	}
	db.dropItems(v, "descriptions", db.table("descriptions")[0]["id"])

	loaded, err := LoadStore(db.Dump())
	if err != nil {
		t.Fatal(err)
	}
	if got := shownTexts(loaded, ""); got != "One" {
		t.Errorf("the full list shows %q, want One", got)
	}
	if got := shownTexts(loaded, v); got != "Two" {
		t.Errorf("the version shows %q, want Two", got)
	}
	if len(loaded.table("descriptions")) != 3 || loaded.table("descriptions")[2]["body"] != "Text Three" {
		t.Errorf("a profile text was lost on loading: %v", loaded.table("descriptions"))
	}
}

// Removing the picture cannot be undone, so the button in the picture window opens a question and
// only the answer posts the removal.
func TestRemovePictureAsksFirst(t *testing.T) {
	db := NewStore()
	if page := mustAsk(t, db, "GET", "/?tab=profile", "", 200); strings.Contains(page, "Remove picture") {
		t.Error("a document with no picture offers to remove one")
	}
	db.Photo = base64.StdEncoding.EncodeToString(placeholderPhoto())
	page := mustAsk(t, db, "GET", "/?tab=profile", "", 200)
	dlg := page[strings.Index(page, `id="picbox"`):]
	dlg = dlg[:strings.Index(dlg, "</dialog>")]
	if !strings.Contains(dlg, `action="/profile/photo/remove"`) || !strings.Contains(dlg, "cannot be undone") {
		t.Errorf("no question before the picture goes:\n%s", dlg)
	}
	if strings.Contains(page, `type="submit" form="photoremove"`) || strings.Contains(page, `id="photoremove"`) {
		t.Error("the button in the picture window still removes the picture at once")
	}
}

// An emptied profile text is refused in words about a profile text, and a bullet point keeps its
// own words.
func TestEmptiedTextsSayWhatTheyAre(t *testing.T) {
	db := NewStore()
	mustAsk(t, db, "POST", "/entries/descriptions", form("label", "One", "body", "Text"), 204)
	w := ask(db, "POST", "/entries/descriptions", form("id", db.table("descriptions")[0]["id"], "label", "One", "body", " "))
	if w.Code != 400 || !strings.Contains(w.Text(), "profile text") || strings.Contains(w.Text(), "bullet") {
		t.Errorf("an emptied profile text answered %d %q", w.Code, w.Text())
	}
	w = ask(db, "POST", "/entries/descriptions", form("label", " ", "body", "Text"))
	if w.Code != 400 || !strings.Contains(w.Text(), "profile text") {
		t.Errorf("a profile text with no label answered %d %q", w.Code, w.Text())
	}
	w = ask(db, "POST", "/entries/bullets", form("body", " "))
	if w.Code != 400 || !strings.Contains(w.Text(), "bullet point") {
		t.Errorf("an empty bullet point answered %d %q", w.Code, w.Text())
	}
}
