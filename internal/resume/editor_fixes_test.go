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
