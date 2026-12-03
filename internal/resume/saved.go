package resume

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"offgridresume/internal/web"
)

type appErr string

func (e appErr) Error() string { return string(e) }

const errNoName = appErr("give this version a name, for example the job title you are applying for")

const errNameTaken = appErr("there is already a version with this name, give this one another")

const errNoVersion = appErr("that saved version is gone")

// nameTaken reports whether a saved version other than `except` already goes by this name.
// Names are compared without case and surrounding space, the way a person reads them.
func nameTaken(db *Store, name, except string) bool {
	for _, r := range db.Resumes {
		if r["id"] != except && nameKey(r["job_title"]) == nameKey(name) {
			return true
		}
	}
	return false
}

// A saved version snapshots the bullets too. They are not in `sections`, because they are
// reached through their job rather than from the rail, and leaving them out of the snapshot
// meant every saved resume rendered its jobs as bare title lines with no bullets at all.
var snapshotSections = append(append([]Section{}, sections...), bulletSection)

// holdsTicks reports whether a saved version keeps its own ticks for this table. Extra lines
// are part of the person and print on every version, so their tick stays on the row.
func holdsTicks(table string) bool {
	return slices.ContainsFunc(snapshotSections, func(s Section) bool { return s.Table == table })
}

// openVersion is the saved version a request works in: the "resume" value the editor sends
// while a version is open, or "" for the full list. A value that names no version is an
// error, so a write meant for a version can never land in the full list instead.
func openVersion(db *Store, r *web.Request) (string, error) {
	id := strings.TrimSpace(r.FormValue("resume"))
	if id != "" && db.row("resumes", id) == nil {
		return "", errNoVersion
	}
	return id, nil
}

// hiddenOwn is the ids of the own fields a resume leaves off, like the personal details it
// hides. A saved version keeps its own list, and the full list is the rows ticked off.
func hiddenOwn(db *Store, resumeID string) map[string]bool {
	out := map[string]bool{}
	if v := db.row("resumes", resumeID); resumeID != "" && v != nil {
		for _, id := range strings.Split(v["hidden_own"], ",") {
			if id != "" {
				out[id] = true
			}
		}
		return out
	}
	for _, r := range db.table("extra_lines") {
		if r["archived"] == "1" {
			out[r["id"]] = true
		}
	}
	return out
}

// joinIDs writes a set of ids as the list a version stores, in id order.
func joinIDs(ids map[string]bool) string {
	list := make([]string, 0, len(ids))
	for id := range ids {
		list = append(list, id)
	}
	slices.SortFunc(list, func(a, b string) int { return atoi(a) - atoi(b) })
	return strings.Join(list, ",")
}

// setTick is the one place a tick is written. With a version open it adds the row to that
// version or takes it out, and the row itself is left alone; with none open it is the row's
// own archived flag, which is what the full list and every new version start from. An own
// field is the same, except that a version lists the ones it hides instead of the ones it holds.
func setTick(db *Store, resumeID, table, id string, on bool) {
	if v := db.row("resumes", resumeID); table == extraLines.Table && resumeID != "" && v != nil {
		hidden := hiddenOwn(db, resumeID)
		if on {
			delete(hidden, id)
		} else {
			hidden[id] = true
		}
		v["hidden_own"], v["updated_at"] = joinIDs(hidden), now()
		return
	}
	if resumeID == "" || !holdsTicks(table) {
		db.update(table, id, map[string]string{"archived": archivedFlag(on)})
		return
	}
	if on {
		db.addItem(resumeID, table, id)
	} else {
		db.dropItems(resumeID, table, id)
	}
	if v := db.row("resumes", resumeID); v != nil {
		v["updated_at"] = now()
	}
}

// asTicked reads the tick of every row from the open version: a row the version holds is on,
// any other is off. rows must be copies, which rowsOf gives, because the flag written here is
// only what the editor shows and never what is stored.
func asTicked(db *Store, resumeID, table string, rows []map[string]string) []map[string]string {
	if table == extraLines.Table && resumeID != "" {
		hidden := hiddenOwn(db, resumeID)
		for _, r := range rows {
			r["archived"] = boolStr(hidden[r["id"]])
		}
		return rows
	}
	if resumeID == "" || !holdsTicks(table) {
		return rows
	}
	on := db.ticked(resumeID, table)
	for _, r := range rows {
		r["archived"] = boolStr(!on[r["id"]])
	}
	return rows
}

// textShown reports whether a resume shows a profile text other than `except`.
func textShown(db *Store, resumeID, except string) bool {
	for _, r := range asTicked(db, resumeID, "descriptions", rowsIn(db, resumeID, "descriptions")) {
		if r["archived"] != "1" && r["id"] != except {
			return true
		}
	}
	return false
}

// showOnlyText shows one profile text in a resume and hides every other: a resume prints one
// profile text, so showing a second one is choosing it instead of the first.
func showOnlyText(db *Store, resumeID, id string) {
	for _, r := range db.table("descriptions") {
		setTick(db, resumeID, "descriptions", r["id"], r["id"] == id)
	}
}

// oneTextPerResume brings a document that shows several profile texts in one resume to one:
// the first one shown, in the order the resume reads them, stays and the others are hidden.
// Nothing is deleted, and it changes nothing in a document that already shows one or none.
func oneTextPerResume(db *Store) {
	rows := rowsOf(db, "descriptions", byPos)
	shown := false
	for _, r := range rows {
		if r["archived"] == "1" {
			continue
		}
		if shown {
			db.row("descriptions", r["id"])["archived"] = "1"
		}
		shown = true
	}
	for _, v := range db.Resumes {
		on, kept := db.ticked(v["id"], "descriptions"), false
		for _, r := range rows {
			if !on[r["id"]] {
				continue
			}
			if kept {
				db.dropItems(v["id"], "descriptions", r["id"])
			}
			kept = true
		}
	}
}

// headlineIntoTexts moves the headline from the personal details into the profile texts, where
// each text keeps its own. A text with no headline of its own takes the one the document held,
// so every resume prints the headline it printed before.
//
// A resume that hid the headline with its eye keeps printing none. Where a text is shown by
// resumes that hide the headline and by resumes that show it, the hiding ones are moved to a
// copy of the text with no headline. Where every resume that shows a text hides the headline,
// that text takes none, so the hidden headline is not kept.
//
// The old key is dropped once there is a text to take it. A document with no profile text at all
// keeps it, unseen, so a headline typed once is not thrown away.
func headlineIntoTexts(db *Store) {
	head, has := db.Profile["headline"]
	// the full list and each version, with the text each shows and whether it hid the headline
	type view struct {
		id   string
		hide bool
	}
	views := []view{{"", profileHidden(db.Profile, "headline")}}
	holders := []map[string]string{db.Profile}
	for _, r := range db.Resumes {
		views = append(views, view{r["id"], profileHidden(r, "headline")})
		holders = append(holders, r)
	}
	users := map[string][]view{}
	for _, v := range views {
		if rows := selected(db, "descriptions", v.id); len(rows) > 0 {
			users[rows[0]["id"]] = append(users[rows[0]["id"]], v)
		}
	}
	texts := slices.Clone(db.table("descriptions"))
	if has {
		for _, t := range texts {
			if _, ok := t["headline"]; ok {
				continue
			}
			t["headline"] = head
			var hiders, showers int
			for _, v := range users[t["id"]] {
				if v.hide {
					hiders++
				} else {
					showers++
				}
			}
			switch {
			case head == "" || hiders == 0:
			case showers == 0:
				t["headline"] = ""
			default:
				// the copy goes at the end of the list, and only what hid the headline shows it
				cp := maps.Clone(t)
				cp["id"] = strconv.Itoa(db.Seq["descriptions"])
				db.Seq["descriptions"]++
				cp["headline"], cp["archived"] = "", "1"
				cp["pos"] = strconv.Itoa(maxPos(db, "descriptions") + 1)
				db.setTable("descriptions", append(db.table("descriptions"), cp))
				for _, v := range users[t["id"]] {
					switch {
					case !v.hide:
					case v.id == "":
						t["archived"], cp["archived"] = "1", "0"
					default:
						db.dropItems(v.id, "descriptions", t["id"])
						db.addItem(v.id, "descriptions", cp["id"])
					}
				}
			}
		}
		if head == "" || len(texts) > 0 {
			delete(db.Profile, "headline")
		}
	}
	// the eye of the headline is gone with the field
	for _, m := range holders {
		if profileHidden(m, "headline") {
			m["hidden"] = strings.Join(slices.DeleteFunc(strings.Split(m["hidden"], ","),
				func(f string) bool { return f == "headline" }), ",")
		}
	}
}

// plainDate turns a stored time stamp into the date a person reads, "20 Nov 2026".
func plainDate(stamp string) string {
	t, err := time.Parse("2006-01-02 15:04:05", stamp)
	if err != nil {
		return stamp
	}
	return t.Format("2 Jan 2006")
}

func registerSavedRoutes(mux *web.Mux, db *Store) {
	mux.HandleFunc("GET /saved", func(w *web.Response, r *web.Request) {
		web.Redirect(w, r, "/", web.StatusSeeOther)
	})

	// Saving from the full list keeps what is ticked there, with the default look, language and
	// order, and the personal details shown there. Saving with a version open makes a copy of
	// that version. Either way the new version is what the editor opens next.
	mux.HandleFunc("POST /saved", func(w *web.Response, r *web.Request) {
		name := strings.TrimSpace(r.FormValue("name"))
		if name == "" {
			fail(w, errNoName)
			return
		}
		if nameTaken(db, name, "") {
			fail(w, errNameTaken)
			return
		}
		from, err := openVersion(db, r)
		if err != nil {
			fail(w, err)
			return
		}
		vals := map[string]string{
			"job_title": name, "company": r.FormValue("company"),
			"template": getSetting(db, "default_template"), "accent": getSetting(db, "accent"),
			"show_photo": boolStr(getSetting(db, "show_photo") != "0"),
			"max_pages":  "1", "folder": slug(r.FormValue("company")),
			"description": strings.TrimSpace(r.FormValue("description")),
			"lang":        getSetting(db, "lang"), "order": getSetting(db, "order"),
			"hidden": db.Profile["hidden"], "hidden_own": joinIDs(hiddenOwn(db, "")),
		}
		if from != "" {
			src := db.row("resumes", from)
			for _, k := range append([]string{"template", "accent", "show_photo", "lang", "order", "max_pages", "hidden", "hidden_own", manualKey}, orderColumns()...) {
				vals[k] = src[k]
			}
		} else {
			adoptEntryOrder(db, vals)
		}
		id, err := db.insert("resumes", vals)
		if err != nil {
			fail(w, err)
			return
		}
		for _, s := range snapshotSections {
			if from != "" {
				for item := range db.ticked(from, s.Table) {
					db.addItem(id, s.Table, item)
				}
				continue
			}
			for _, row := range liveRows(db, s.Table, byPos) {
				db.addItem(id, s.Table, row["id"])
			}
		}
		web.Redirect(w, r, "/saved/"+id, web.StatusSeeOther)
	})

	// The name and the description of a version. Neither is printed: the name is how the list
	// tells versions apart, the description says what one is for.
	mux.HandleFunc("POST /saved/{id}/edit", func(w *web.Response, r *web.Request) {
		id := r.PathValue("id")
		v := db.row("resumes", id)
		if v == nil {
			web.NotFound(w, r)
			return
		}
		name := strings.TrimSpace(r.FormValue("name"))
		if name == "" {
			fail(w, errNoName)
			return
		}
		if nameTaken(db, name, id) {
			fail(w, errNameTaken)
			return
		}
		v["job_title"], v["description"], v["updated_at"] = name, strings.TrimSpace(r.FormValue("description")), now()
		back(w, r)
	})

	// Download a version. The browser has no folder to write to, so the answer is the file name
	// and the PDF base64 beside it, and app.js makes the download. The name is asked for at each
	// download and is not stored.
	mux.HandleFunc("POST /saved/{id}/export", func(w *web.Response, r *web.Request) {
		wrote(w, db, r.PathValue("id"), strings.TrimSpace(r.FormValue("filename")))
	})

	// Opening a version is the editor itself, working in that version.
	mux.HandleFunc("GET /saved/{id}", func(w *web.Response, r *web.Request) {
		id := r.PathValue("id")
		if db.row("resumes", id) == nil {
			web.NotFound(w, r)
			return
		}
		editorPage(w, r, db, id)
	})

	// Preview and export are the same bytes: the browser's own PDF viewer renders what the
	// file will contain, so there is no separate preview path that can drift.
	mux.HandleFunc("GET /saved/{id}/pdf", func(w *web.Response, r *web.Request) {
		pdf, _, err := renderResume(db, r.PathValue("id"))
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Cache-Control", "no-store")
		if err := pdf.Output(w); err != nil {
			fmt.Println("pdf:", err)
		}
	})

	// Which side column items of the double column template did not fit on the page, as a JSON
	// list of names, empty when everything did. The editor shows a warning when it is not.
	mux.HandleFunc("GET /pdf/overflow", func(w *web.Response, r *web.Request) {
		answerOverflow(w, db, "")
	})
	mux.HandleFunc("GET /saved/{id}/pdf/overflow", func(w *web.Response, r *web.Request) {
		answerOverflow(w, db, r.PathValue("id"))
	})

	// Flip one tick of a version. The editor writes ticks through /entries with the version
	// named; this is the same write addressed the other way round.
	mux.HandleFunc("POST /saved/{id}/toggle/{kind}/{item}", func(w *web.Response, r *web.Request) {
		id, kind, item := r.PathValue("id"), r.PathValue("kind"), r.PathValue("item")
		if _, ok := sectionFor(kind); !ok || !holdsTicks(kind) {
			web.Error(w, "unknown section", web.StatusNotFound)
			return
		}
		if db.row("resumes", id) == nil {
			web.NotFound(w, r)
			return
		}
		setTick(db, id, kind, item, !db.hasItem(id, kind, item))
		web.Redirect(w, r, fmt.Sprintf("/saved/%s#%s-%s", id, kind, item), web.StatusSeeOther)
	})

	mux.HandleFunc("POST /saved/{id}/generate", func(w *web.Response, r *web.Request) {
		wrote(w, db, r.PathValue("id"), "")
	})

	mux.HandleFunc("POST /saved/{id}/delete", func(w *web.Response, r *web.Request) {
		db.remove("resumes", r.PathValue("id"))
		web.Redirect(w, r, "/saved", web.StatusSeeOther)
	})
}

// wrote renders a saved version and answers with what the dialog needs plus the file itself.
// There is no disk to write to, so the JSON carries the file name and the PDF base64 beside
// it, and app.js makes the download.
func wrote(w *web.Response, db *Store, resumeID, filename string) {
	pdf, data, err := renderResume(db, resumeID)
	if err != nil {
		fail(w, err)
		return
	}
	var buf strings.Builder
	enc := base64.NewEncoder(base64.StdEncoding, &buf)
	if err := pdf.Output(enc); err != nil {
		fail(w, err)
		return
	}
	enc.Close()

	// Constant and neutral by default: a datestamped name would tell the recruiter you wrote
	// it the morning you applied.
	name := strings.TrimSuffix(filename, ".pdf")
	if name == "" {
		name = "resume-" + slug(data.Name)
	}
	if name == "resume-" {
		name = "resume"
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"path": name + ".pdf", "pages": pdf.PageCount(), "pdf": buf.String(),
	})
}

func boolStr(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// slug is what a file name is made of, and what a saved version's folder used to be.
func slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for from, to := range map[string]string{"á": "a", "à": "a", "ä": "a", "é": "e", "è": "e",
		"ë": "e", "í": "i", "ï": "i", "ó": "o", "ö": "o", "ú": "u", "ü": "u"} {
		s = strings.ReplaceAll(s, from, to)
	}
	var b strings.Builder
	dash := false
	for _, r := range s {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			dash = false
		case !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}
