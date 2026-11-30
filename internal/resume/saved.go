package resume

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"offgridresume/internal/web"
)

type appErr string

func (e appErr) Error() string { return string(e) }

const errNoName = appErr("give this version a name, for example the job title you are applying for")

const errNameTaken = appErr("there is already a version with this name, give this one another")

// nameTaken reports whether a saved version already goes by this name. Names are compared
// without case and surrounding space, the way a person reads them.
func nameTaken(db *Store, name string) bool {
	for _, r := range db.Resumes {
		if nameKey(r["job_title"]) == nameKey(name) {
			return true
		}
	}
	return false
}

// A saved version snapshots the bullets too. They are not in `sections`, because they are
// reached through their job rather than from the rail, and leaving them out of the snapshot
// meant every saved resume rendered its jobs as bare title lines with no bullets at all.
var snapshotSections = append(append([]Section{}, sections...), bulletSection)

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

	// Saving from the editor keeps what is on screen: every entry that is not archived,
	// under a name you choose. Untick from there to tailor it to one vacancy.
	mux.HandleFunc("POST /saved", func(w *web.Response, r *web.Request) {
		name := strings.TrimSpace(r.FormValue("name"))
		if name == "" {
			fail(w, errNoName)
			return
		}
		if nameTaken(db, name) {
			fail(w, errNameTaken)
			return
		}
		id, err := db.insert("resumes", map[string]string{
			"job_title": name, "company": r.FormValue("company"),
			"template": getSetting(db, "default_template"), "accent": getSetting(db, "accent"),
			"show_photo": boolStr(getSetting(db, "show_photo") != "0"),
			"max_pages":  "1", "folder": slug(r.FormValue("company")),
			"description": strings.TrimSpace(r.FormValue("description")),
			"lang":        getSetting(db, "lang"), "order": getSetting(db, "order"),
		})
		if err != nil {
			fail(w, err)
			return
		}
		for _, s := range snapshotSections {
			for _, row := range liveRows(db, s.Table, byPos) {
				db.addItem(id, s.Table, row["id"])
			}
		}
		web.Redirect(w, r, "/saved/"+id, web.StatusSeeOther)
	})

	// Save over an existing version: it takes whatever is ticked in the editor right now.
	mux.HandleFunc("POST /saved/{id}/store", func(w *web.Response, r *web.Request) {
		id := r.PathValue("id")
		db.dropItems(id, "", "")
		for _, s := range snapshotSections {
			for _, row := range liveRows(db, s.Table, byPos) {
				db.addItem(id, s.Table, row["id"])
			}
		}
		if resume := db.row("resumes", id); resume != nil {
			resume["updated_at"] = now()
		}
		back(w, r)
	})

	// Load a version back into the editor: tick exactly what it holds, untick the rest.
	// The entries themselves are untouched, only whether each one is on the resume.
	mux.HandleFunc("POST /saved/{id}/load", func(w *web.Response, r *web.Request) {
		id := r.PathValue("id")
		// Without this, an id that matches no version leaves every row outside an empty
		// selection, which archives the entire pool in one request.
		if db.row("resumes", id) == nil {
			web.NotFound(w, r)
			return
		}
		for _, s := range snapshotSections {
			on := db.ticked(id, s.Table)
			for _, row := range db.table(s.Table) {
				row["archived"] = boolStr(!on[row["id"]])
			}
		}
		back(w, r)
	})

	// Export used to write a PDF into a folder you typed. In the browser it answers with the
	// same two facts the dialog always showed, plus the bytes themselves, and app.js turns
	// them into a download. The file name still comes from the dialog; the folder is now the
	// browser's, so `dir` is accepted and ignored rather than removed, which keeps the form
	// and the route identical to the one the template writes.
	mux.HandleFunc("POST /saved/{id}/export", func(w *web.Response, r *web.Request) {
		wrote(w, db, r.PathValue("id"), strings.TrimSpace(r.FormValue("filename")))
	})

	mux.HandleFunc("GET /saved/{id}", func(w *web.Response, r *web.Request) {
		id := r.PathValue("id")
		resume := db.row("resumes", id)
		if resume == nil {
			web.NotFound(w, r)
			return
		}
		ticked := map[string]bool{}
		for _, it := range db.Items {
			if it["resume_id"] == id {
				ticked[it["kind"]+":"+it["item_id"]] = true
			}
		}
		type sec struct {
			Section
			Rows []map[string]string
		}
		var data []sec
		tabs := []tab{{"profile", "Personal details", ""}}
		for _, s := range sections {
			rows := liveRows(db, s.Table, orderOf(db, s.Table))
			data = append(data, sec{s, rows})
			tabs = append(tabs, tab{s.Table, s.Title, strconv.Itoa(len(rows))})
		}
		render(w, r, db, "app.html", map[string]any{
			"Resume": resume, "Sections": data, "Ticked": ticked, "Tabs": tabs,
			"Saved": rowsOf(db, "resumes", byCreated), "PDF": "/saved/" + id + "/pdf",
			"OutDir": getSetting(db, "out_dir"), "Version": version,
			"Templates": TemplateList(), "Template": resume["template"],
			"Accents": accents, "Accent": resume["accent"],
			// The rail is drawn on this screen too, tick-all and all, so it needs the same key
			// the pool editor sets.
			"PoolState": poolTickState(db),
		})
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

	mux.HandleFunc("POST /saved/{id}/toggle/{kind}/{item}", func(w *web.Response, r *web.Request) {
		id, kind, item := r.PathValue("id"), r.PathValue("kind"), r.PathValue("item")
		if _, ok := sectionFor(kind); !ok {
			web.Error(w, "unknown section", web.StatusNotFound)
			return
		}
		if db.hasItem(id, kind, item) {
			db.dropItems(id, kind, item)
			if kind == "experiences" {
				for _, b := range db.Tables["bullets"] {
					if b["experience_id"] == item {
						db.dropItems(id, "bullets", b["id"])
					}
				}
			}
		} else {
			db.addItem(id, kind, item)
			// Ticking a job brings its bullets with it; untick the ones this application
			// does not need. A job that renders as a bare title line is never what you meant.
			if kind == "experiences" {
				for _, b := range db.Tables["bullets"] {
					if b["experience_id"] == item && b["archived"] != "1" {
						db.addItem(id, "bullets", b["id"])
					}
				}
			}
		}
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
