package resume

import (
	"embed"
	"encoding/base64"
	"fmt"
	"html/template"
	"slices"
	"strconv"
	"strings"

	"offgridresume/internal/web"
)

// version is what the help dialog reports. X.Y.Z, one component per update.
const version = "1.0.0"

// The templates ride inside the WASM binary. app.css and app.js stay ordinary static files,
// because the browser fetches those itself.
//
//go:embed templates/*.gohtml
var assets embed.FS

// dict lets a template pass several values to a sub-template, which html/template has no
// syntax for. It is the only helper the templates need.
var tpl = template.Must(template.New("").Funcs(template.FuncMap{
	"dict": func(kv ...any) map[string]any {
		m := map[string]any{}
		for i := 0; i+1 < len(kv); i += 2 {
			m[fmt.Sprint(kv[i])] = kv[i+1]
		}
		return m
	},
	// A stored date is "YYYY-MM" or bare "YYYY"; the month select and year field that edit
	// it need the two halves apart to preselect and prefill themselves.
	"monthOf": func(v string) string {
		if len(v) >= 7 && v[4] == '-' {
			return v[5:7]
		}
		return ""
	},
	"yearOf": func(v string) string {
		if len(v) >= 4 {
			return v[:4]
		}
		return ""
	},
	// tickState is what a tick-all control reads to decide which of the three faces to show.
	// tickAllState is the same question asked about a whole screen rather than one list, which
	// is not the same thing on the work experience screen: its bullet points are rows the
	// control writes to, so they are rows its own face has to count.
	"tickState":    tickState,
	"tickAllState": tickAllState,
	"bulletsOf":    bulletsOf,
	// bulletsOwnedBy and bulletParent serve the fold-out of a job and of a study alike.
	"bulletsOwnedBy": bulletsOwnedBy,
	"bulletParent":   func(table string) string { return bulletParent[table] },
	// A saved version's time stamp read as a date: "20 Nov 2026".
	"plainDate": plainDate,
	// The theme button's title says the mode in force. app.js says the same words.
	"themeWord": func(mode string) string { return "Theme: " + mode },
	// rowView is what a row of a list shows, and profileHidden whether a personal detail is
	// left off the resume.
	"rowView":       rowView,
	"profileHidden": profileHidden,
	// noun is a section's singular without its article, for "New job"; required names the
	// fields a new entry needs before it can be kept, for the line under its form.
	"noun": func(s string) string {
		return strings.TrimPrefix(strings.TrimPrefix(s, "an "), "a ")
	},
	"required": func(s Section) string {
		var names []string
		for _, f := range s.Fields {
			if f.Req {
				names = append(names, f.Label)
			}
		}
		return strings.Join(names, " and ")
	},
}).ParseFS(assets, "templates/*.gohtml"))

// ---------- the section registry ----------
// One entry per pool table. It drives the pool page, the generic CRUD handler and the resume
// tick list, so adding a section is one entry here plus a render call, nothing else.

type Field struct {
	// kind: text | wide | grow | area | month | year | check | ref | pick | opentext, oldmonth and
	// oldgrow (a month and a grow that draw only while the row has a value), plus the
	// three that draw the date line of a job, a study or an activity: dates is the first of
	// them and draws From, To and the Current tick together from the three fields of the row;
	// dend and dcheck stand for To and the tick and draw nothing of their own. They are still
	// fields, because the registry is also what the save handler reads values from.
	// wide is a one-line text input that still takes the whole row in a Paired grid, for the
	// long free-text fields (an employer, an institution) that read as half a word when a
	// picker or a date squeezes them to half width.
	//
	// grow is wide's taller relative: a field whose value still belongs on one line of the
	// resume, but which is worth reading two or three lines of while you write it. It draws as
	// a textarea starting at two lines and gaining a line whenever the text wraps, and refuses
	// Enter, so no newline ever reaches a value the renderer prints on one line. area is the
	// same control for the three real bodies, where Enter is content and is kept. opentext is
	// grow plus a plain list of Options printed underneath as a cheat sheet, shown for
	// reference rather than offered as a menu.
	Name, Label, Kind string
	Req               bool     // the column had a NOT NULL CHECK, so the browser blocks a blank
	Options           []Option // for kind pick, or the reference list for kind opentext
}

// Option is one choice in a picker. Value is what lands in the store and on the resume;
// Hint explains it while you are choosing and is never rendered.
type Option struct{ Value, Hint string }

// The Council of Europe's levels, strongest first, plus the word people actually use for a
// first language. Only the short code reaches the resume.
var languageLevels = []Option{
	{"Native", "First language"},
	{"C2", "Near native, precise in any professional setting"},
	{"C1", "Fluent, comfortable including meetings and reports"},
	{"B2", "Good, holds up in most work conversations and written material"},
	{"B1", "Reasonable, familiar work topics with some effort"},
	{"A2", "Basic, simple exchanges and straightforward information"},
	{"A1", "Beginner, a few phrases"},
}

type Section struct {
	Table, Title     string
	Singular, Plural string // used in buttons and empty states, so the copy reads as English
	Label            string // column shown as the one-line summary of a record
	Meta             string // second column on the record line, for context
	Paired           bool   // lay the form out in two related columns rather than one
	// With names a second table edited on the same screen, beside this one. Licences and
	// certificates render as one block on the resume, so they are edited as one screen rather
	// than two rail entries that have to be kept in step by hand. The partner keeps its own
	// table, its own rows and its own tick kind: this is where they are edited, not what
	// they are.
	With   string
	Hidden bool // edited through another section's screen, so not its own rail entry
	Fields []Field
}

// sectionOrder is the stored section order of the saved version open in the editor, or the
// settings default when none is.
func sectionOrder(db *Store, resumeID string) string {
	if resumeID != "" {
		if resume := db.row("resumes", resumeID); resume != nil {
			return resume["order"]
		}
	}
	return getSetting(db, "order")
}

// The order here is the order of the rail, of the tick list on a saved version, and of the
// page itself: profile, work, education, licences, certificates, skills, languages,
// activities. It is deliberately the order a reader screens in, so working top to bottom in
// the editor is working down in importance. Licences sit above certificates because the two
// render as one block in that order (render.go:credentials), and both sit above skills
// because a credential is a pass/fail filter while a skill only ranks. Changing this list
// changes all three at once.
var sections = []Section{
	{"descriptions", "Profile texts", "a profile text", "profile texts", "label", "body", false, "", false, []Field{
		{"label", "Label", "text", true, nil},
		{"headline", "Headline", "text", false, nil},
		{"body", "Description", "area", true, nil},
	}},
	{"experiences", "Experience", "a job", "jobs", "role", "org", true, "", false, []Field{
		// The role leads, because it is what you recognise a job by, then the employer and the
		// location side by side, the text, and one line of dates with the Current tick behind
		// them. The bullet points follow under the form.
		{"role", "Role", "grow", true, nil},
		{"org", "Employer", "text", true, nil}, {"place", "Location", "text", false, nil},
		{"body", "Description", "area", false, nil},
		{"date_start", "From", "dates", false, nil}, {"date_end", "To", "dend", false, nil},
		{"is_current", "Current job", "dcheck", false, nil},
	}},
	// A study is edited like a job: the programme leads on a row of its own, because a
	// programme's full title runs long, then the institution and the location side by side, a
	// text, one line of dates with the Current tick, and bullet points of its own. The expected
	// end and the note of a document written before 0.3.0 stay in the document and on the page,
	// and the form shows them only for a study that has one (the old kinds), because the
	// Current tick and the text take their place. They stay fields so that saving the form
	// cannot empty a value nobody can see.
	{"education", "Education", "a study", "studies", "program", "institution", true, "", false, []Field{
		{"program", "Programme", "wide", true, nil},
		{"institution", "Institution", "text", true, nil}, {"place", "Location", "text", false, nil},
		{"body", "Description", "area", false, nil},
		{"date_start", "From", "dates", false, nil}, {"date_end", "To", "dend", false, nil},
		{"is_current", "Current study", "dcheck", false, nil},
		{"expected_end", "Expected end", "oldmonth", false, nil},
		{"note", "Note", "oldgrow", false, nil},
	}},
	// name and issuer are the same problem as institution and programme above: a licence's
	// full title and the body that issued it both run long, so both are "wide" and keep their
	// existing order. expires stays a plain month field and pairs as before.
	{"licences", "Licences & certificates", "a licence", "licences", "name", "expires", true,
		"certificates", false, []Field{
			{"name", "Licence or registration", "wide", true, nil},
			{"issuer", "Issued by", "wide", false, nil},
			{"expires", "Valid until", "month", false, nil},
		}},
	{"certificates", "Certificates", "a certificate", "certificates", "name", "year", false,
		"", true, []Field{
			{"name", "Name", "text", true, nil}, {"year", "Year", "year", false, nil},
		}},
	// Skills and languages are two blocks on the page, but one subject in the editor, so they
	// are one screen with two lists, the way licences and certificates are.
	{"skills", "Skills & languages", "a skill", "skills", "name", "", false, "languages", false, []Field{
		{"name", "Skill", "grow", true, nil},
	}},
	// level used to be a picker limited to the seven CEFR codes; it is free text now, because
	// "conversational" or "can get by in a meeting" says more to most readers than a code they
	// have to look up. languageLevels stays attached as the field's Options, not to constrain
	// what can be typed, but so the dialog can print the same seven pairs as a cheat sheet to
	// read while writing. Whatever lands in the box is what prints on the resume, verbatim.
	{"languages", "Languages", "a language", "languages", "name", "level", true, "", true, []Field{
		{"name", "Language", "text", true, nil},
		{"level", "Level", "opentext", false, languageLevels},
	}},
	// An activity keeps its title, which is what the row and every older activity carry, and
	// gains a role and an organisation side by side, the text and the same date line as a job,
	// in the order of a job. A board role is the title "Board" in the organisation "A club" with
	// a role and a period.
	{"activities", "Activities", "an activity", "activities", "title", "org", true, "", false, []Field{
		{"title", "Title", "wide", true, nil},
		{"role", "Role", "text", false, nil}, {"org", "Organisation", "text", false, nil},
		{"body", "Description", "area", false, nil},
		{"date_start", "From", "dates", false, nil}, {"date_end", "To", "dend", false, nil},
		{"is_current", "Current", "dcheck", false, nil},
	}},
}

// bullets are edited inside the job they belong to, so they are not a category, but they
// still go through the same generic add, edit, tick, reorder and delete machinery.
var bulletSection = Section{
	Table: "bullets", Title: "Bullet points",
	Singular: "a bullet point", Plural: "bullet points",
	Label: "body", Meta: "",
	Fields: []Field{{"body", "Text", "area", true, nil}},
}

// An extra line is an own field of the personal details: a name, which only the editor shows,
// and a value, which is what prints. It is part of the person rather than a section of the
// resume, so it stays out of the rail and out of the tick lists; every resume renders every
// extra line that is not hidden.
var extraLines = Section{
	Table: "extra_lines", Title: "Extra fields",
	Singular: "a field", Plural: "extra fields",
	Label: "label", Meta: "value", Paired: true,
	// Neither half is required on its own, only that the line says something: a field is
	// named first and filled in later, and a value can be typed before it has a name.
	Fields: []Field{
		{"label", "Field name", "text", false, nil},
		{"value", "Value", "text", false, nil},
	},
}

func sectionFor(table string) (Section, bool) {
	for _, s := range append(sections, extraLines, bulletSection) {
		if s.Table == table {
			return s, true
		}
	}
	return Section{}, false
}

// What a Dutch resume header is expected to carry, paired left and right. Anything else is
// a field you add yourself, which is what extra lines are for. The street and the postcode are
// optional: left empty, only the city prints.
var profileFields = []Field{
	{"full_name", "Full name", "text", false, nil},
	{"phone", "Phone", "text", false, nil}, {"email", "Email", "text", false, nil},
	{"street", "Street and number", "text", false, nil}, {"postcode", "Postcode", "text", false, nil},
	{"city", "City", "text", false, nil}, {"country", "Country", "text", false, nil},
	{"linkedin", "LinkedIn", "text", false, nil},
}

// cvLanguageNames is what the Look panel offers for each code in cvLanguages: the language in its
// own name first, then the English name in brackets, for anyone choosing by the word they know.
// English needs no second name. The codes are what is stored.
var cvLanguageNames = map[string]string{
	"en": "English", "nl": "Nederlands (Dutch)", "fr": "Français (French)", "de": "Deutsch (German)",
	"es": "Español (Spanish)", "it": "Italiano (Italian)", "pt": "Português (Portuguese)",
}

// cvLanguageOptions is the CV language picker, in the order of cvLanguages.
func cvLanguageOptions() []Option {
	opts := make([]Option, 0, len(cvLanguages))
	for _, code := range cvLanguages {
		opts = append(opts, Option{Value: code, Hint: cvLanguageNames[code]})
	}
	return opts
}

// pdfName is the file name a download starts as: "CV" and the full name. It is only a start,
// because the name is asked for each time and can be changed there.
func pdfName(db *Store) string {
	return strings.TrimSpace("CV " + strings.TrimSpace(db.Profile["full_name"]))
}

// showPhoto answers "photo?" for whatever is on screen: the saved version if one is open,
// otherwise the global default the live preview uses.
func showPhoto(db *Store, resumeID string) bool {
	if resumeID != "" {
		if resume := db.row("resumes", resumeID); resume != nil {
			return resume["show_photo"] != "0"
		}
	}
	return getSetting(db, "show_photo") != "0"
}

// tab is one entry in the category rail. Move is set on a section whose place on the page can
// change, which is every one below Personal details and the profile texts.
type tab struct {
	Key, Title, Count string
	Move              bool
}

// railTabs is the sidebar: Personal details and the profile texts on top, where they always
// print, then every other section in the order the page prints them, the open version's or the
// default one. Languages print as a block of their own but are edited on the skills screen, so
// they have no entry and move with skills.
func railTabs(db *Store, resumeID string) []tab {
	count := func(s Section) string {
		n := db.count(s.Table)
		if s.With != "" {
			n += db.count(s.With) // one screen, one count
		}
		return strconv.Itoa(n)
	}
	tabs := []tab{{Key: "profile", Title: "Personal details"}}
	for _, s := range sections {
		if !slices.Contains(orderKeys, s.Table) && !s.Hidden {
			tabs = append(tabs, tab{Key: s.Table, Title: s.Title, Count: count(s)})
		}
	}
	for _, key := range cleanOrder(sectionOrder(db, resumeID)) {
		if s, ok := sectionFor(key); ok && !s.Hidden {
			tabs = append(tabs, tab{Key: s.Table, Title: s.Title, Count: count(s), Move: true})
		}
	}
	return tabs
}

// railOrder turns the order of the sidebar into a section order: every key it names, with
// languages right after skills unless it is named itself. What it leaves out goes at the end,
// as cleanOrder does for a stored order.
func railOrder(v string) []string {
	keys := strings.Split(v, ",")
	var out []string
	for _, k := range keys {
		k = strings.TrimSpace(k)
		out = append(out, k)
		if k == "skills" && !slices.Contains(keys, "languages") {
			out = append(out, "languages")
		}
	}
	return cleanOrder(strings.Join(out, ","))
}

// tickState is the tri-state a tick-all control reads off a list of rows, whichever table they
// come from: "empty" when there is nothing to tick, "all" or "none" when every row agrees, and
// "mixed" otherwise. Section, pair and rail-wide controls all read the same three words, so
// there is one place that decides what "mixed" means rather than three that could drift apart.
func tickState(rows []map[string]string) string {
	if len(rows) == 0 {
		return "empty"
	}
	on, off := 0, 0
	for _, r := range rows {
		if r["archived"] == "1" {
			off++
		} else {
			on++
		}
	}
	switch {
	case off == 0:
		return "all"
	case on == 0:
		return "none"
	default:
		return "mixed"
	}
}

// poolTickState is tickState over the whole pool: the state of the page-wide control. Bullet
// points are counted with everything else even though they are not a registry section, because
// the control writes to them and a control whose face ignores rows it changes reports
// "everything is on" over a resume with half its bullets missing. With a version open
// the ticks are that version's.
func poolTickState(db *Store, resumeID string) string {
	var all []map[string]string
	for _, t := range poolTickTables() {
		all = append(all, asTicked(db, resumeID, t, rowsOf(db, t, byPos))...)
	}
	return tickState(all)
}

// poolTickTables is every table a tick reaches: the registry's own, plus bullets, which hang
// off a job rather than standing as a section of their own.
func poolTickTables() []string {
	tables := make([]string, 0, len(sections)+1)
	for _, s := range sections {
		tables = append(tables, s.Table)
	}
	return append(tables, bulletSection.Table)
}

// tickAllState is the face a section heading's control shows. It is tickState over the rows the
// control actually writes to, which on the work experience and education screens means the rows
// and every bullet point beneath them: ticking a job without its bullets would leave the job on
// the page with nothing under it, so the control takes both and its face has to agree.
func tickAllState(table string, rows []map[string]string, bullets any) string {
	if bulletParent[table] != "" {
		return tickState(append(append([]map[string]string{}, rows...), bulletsUnder(asRows(bullets), table)...))
	}
	return tickState(rows)
}

// asRows reads a template's own value for a list of rows back as rows. A pane with no bullet
// points passes nothing at all, and an untyped nil inside an any cannot be handed to a typed
// parameter, so both cases meet here rather than at every call site. The name is not rowsOf:
// store.go already has one of those, doing something else entirely.
func asRows(v any) []map[string]string {
	rows, _ := v.([]map[string]string)
	return rows
}

// bulletsOf is the bullet points belonging to one job, for the control inside that job's
// fold-out. The template already filters the same way when it draws the rows; this is that
// filter where a state has to be computed rather than a list drawn.
func bulletsOf(bullets any, jobID string) []map[string]string {
	return bulletsOwnedBy(bullets, "experiences", jobID)
}

// bulletParent is the column that ties a bullet point to the row it belongs to. A bullet
// belongs to a job through experience_id or to a study through education_id, and the other
// column is empty.
var bulletParent = map[string]string{"experiences": "experience_id", "education": "education_id"}

// bulletsOwnedBy is the bullet points of one job or one study, for the control inside its
// fold-out and for the template that draws them.
func bulletsOwnedBy(bullets any, table, id string) []map[string]string {
	col := bulletParent[table]
	var mine []map[string]string
	for _, b := range asRows(bullets) {
		if col != "" && b[col] == id {
			mine = append(mine, b)
		}
	}
	return mine
}

// bulletsUnder is every bullet point under the rows of one table: all the job bullets for
// work experience, all the study bullets for education, and none for any other table.
func bulletsUnder(bullets []map[string]string, table string) []map[string]string {
	var under []map[string]string
	for _, b := range bullets {
		switch {
		case table == "experiences" && b["education_id"] == "":
			under = append(under, b)
		case table == "education" && b["education_id"] != "":
			under = append(under, b)
		}
	}
	return under
}

// setArchivedAll writes the same tick to every row of one table, through setTick, so it lands
// in the open version when there is one and on the rows when there is not. It is the per-row
// tick taken to a whole table.
func setArchivedAll(db *Store, resumeID, table string, on bool) {
	// a resume prints one profile text, so showing them all shows the first
	if rows := rowsIn(db, resumeID, table); table == "descriptions" && on && len(rows) > 0 {
		showOnlyText(db, resumeID, rows[0]["id"])
		return
	}
	setArchivedWhere(db, resumeID, table, "", "", on)
}

// archivedFlag is the stored flag for "on the resume": the tick read the useful way round.
func archivedFlag(on bool) string {
	if on {
		return "0"
	}
	return "1"
}

// setArchivedWhere is setArchivedAll over part of a table: with a column and a value it writes
// only the rows that match, which is how one job's fold-out ticks its own bullet points without
// touching another job's. An empty column means every row, so the two share one loop.
func setArchivedWhere(db *Store, resumeID, table, col, val string, on bool) {
	for _, row := range db.table(table) {
		if col != "" && row[col] != val {
			continue
		}
		setTick(db, resumeID, table, row["id"], on)
	}
}

// ---------- the routes ----------
//
// Twenty-eight routes, against the URLs the templates write into their form actions. There is
// no ListenAndServe: internal/web dispatches them in process. Nothing is snapshotted before a
// write either, because export to a .json file the user owns is the durable copy.

func Routes(db *Store) *web.Mux {
	mux := web.NewMux()

	// The editor. With ?resume= naming a saved version it works in that version; a value that
	// names none, as after an import, is the full list rather than an error page.
	mux.HandleFunc("GET /{$}", func(w *web.Response, r *web.Request) {
		id := r.URL.Query().Get("resume")
		if db.row("resumes", id) == nil {
			id = ""
		}
		editorPage(w, r, db, id)
	})

	// The preview beside the editor: everything not archived, in the default template. Same
	// renderer as an application, so what you see here is what the file will contain. The
	// bytes go back to JS as a blob rather than down a socket.
	mux.HandleFunc("GET /pdf", func(w *web.Response, r *web.Request) {
		pdf, _, err := renderResume(db, "")
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Cache-Control", "no-store")
		pdf.Output(w)
	})

	// Download what is on screen. The file name is asked for in a dialog and starts as the name
	// pdfName gives; the answer is the same JSON an export of a saved version gives, which
	// app.js turns into a download.
	mux.HandleFunc("GET /pdf/name", func(w *web.Response, r *web.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte(pdfName(db)))
	})
	mux.HandleFunc("POST /pdf/download", func(w *web.Response, r *web.Request) {
		name := strings.TrimSpace(r.FormValue("filename"))
		if name == "" {
			name = pdfName(db)
		}
		wrote(w, db, "", name)
	})

	// One handler for every section. New section = one registry entry, no new route.
	mux.HandleFunc("POST /entries/{table}", func(w *web.Response, r *web.Request) {
		s, ok := sectionFor(r.PathValue("table"))
		if !ok {
			web.Error(w, "unknown section", web.StatusNotFound)
			return
		}
		r.ParseForm()
		vals := map[string]string{}
		if r.FormValue("id") == "" {
			next := 0
			if s.Table == "experiences" {
				// slot it in by date, so a job you add later still lands in the right place
				start := formValue(r, "date_start")
				for _, e := range db.table("experiences") {
					if e["date_start"] > start {
						next++
					}
				}
				for _, e := range db.table("experiences") {
					if atoi(e["pos"]) >= next {
						e["pos"] = strconv.Itoa(atoi(e["pos"]) + 1)
					}
				}
			} else {
				next = maxPos(db, s.Table) + 1
			}
			vals["pos"] = strconv.Itoa(next)
		}
		for _, f := range s.Fields {
			v := formValue(r, f.Name)
			// A grow field draws as a textarea so it can stand two or three lines tall while
			// being typed into, but its value belongs on one line of the resume. app.js
			// refuses Enter; this refuses everything else, because a paste never presses a
			// key and neither does a document imported from somewhere else.
			if f.Kind == "grow" || f.Kind == "opentext" {
				v = oneLine(v)
			}
			if f.Name == "headline" {
				v = strings.TrimSpace(v)
			}
			vals[f.Name] = v
		}
		// A new extra line may leave either half blank, but not both: a row with nothing in it
		// draws nothing and is only there to be deleted later. This is the one place the pair
		// is checked together, which is why it is here rather than in the per-field check. A
		// row that is already stored may be emptied, because its box on the page is then empty
		// too and the store has to say the same.
		if s.Table == extraLines.Table && r.FormValue("id") == "" && vals["label"] == "" && vals["value"] == "" {
			fail(w, errBlankExtraLine)
			return
		}
		// a bullet is edited inside its job or its study, so the owner comes along as a hidden
		// value rather than as a field you fill in. The one it does not belong to stays empty.
		if s.Table == "bullets" {
			vals["experience_id"] = formValue(r, "experience_id")
			vals["education_id"] = formValue(r, "education_id")
		}
		rid, err := openVersion(db, r)
		if err != nil {
			fail(w, err)
			return
		}
		if id := r.FormValue("id"); id != "" {
			err = db.update(s.Table, id, vals)
		} else {
			var id string
			// an entry added while a version is open is meant for that version too. A profile
			// text is shown at once only when it is the one the resume would show.
			if id, err = db.insert(s.Table, vals); err == nil && s.Table == "descriptions" {
				setTick(db, rid, s.Table, id, !textShown(db, rid, id))
			} else if err == nil && rid != "" {
				setTick(db, rid, s.Table, id, true)
			}
			// The editor adds a row while its form is being typed in and goes on saving into
			// it, so it needs to know the id it was given.
			w.Header().Set("Location", "/entries/"+s.Table+"/"+id)
		}
		if err != nil {
			failIn(w, s.Table, err)
			return
		}
		back(w, r)
	})

	// The tick beside a row: ticked means it goes on the resume. With no version open it is
	// `archived` read the useful way round, and unticked rows stay in the store and stay
	// editable. With a version open it is that version's tick and the row is left alone.
	mux.HandleFunc("POST /entries/{table}/{id}/visible", func(w *web.Response, r *web.Request) {
		s, ok := sectionFor(r.PathValue("table"))
		if !ok {
			web.Error(w, "unknown section", web.StatusNotFound)
			return
		}
		rid, err := openVersion(db, r)
		if err != nil {
			web.Error(w, err.Error(), web.StatusNotFound)
			return
		}
		if db.row(s.Table, r.PathValue("id")) == nil {
			fail(w, fmt.Errorf("no such row %s/%s", s.Table, r.PathValue("id")))
			return
		}
		on := r.FormValue("on") != ""
		if s.Table == "descriptions" && on {
			// a resume prints one profile text: showing this one hides the others
			showOnlyText(db, rid, r.PathValue("id"))
		} else {
			setTick(db, rid, s.Table, r.PathValue("id"), on)
		}
		back(w, r)
	})

	// The tick-all control on a section's heading: the row tick above, taken to every row of
	// one table in a single write rather than one row at a time.
	//
	// Two tables are not one screen's worth of rows. Work experience owns the bullet points
	// under each job, so ticking the jobs ticks their bullets with them; a job restored to the
	// page with every line beneath it still unticked is not what the button offered. And an
	// `owner` names one job, which is how a single fold-out's own control writes only its own
	// bullets.
	mux.HandleFunc("POST /entries/{table}/visible-all", func(w *web.Response, r *web.Request) {
		s, ok := sectionFor(r.PathValue("table"))
		if !ok {
			web.Error(w, "unknown section", web.StatusNotFound)
			return
		}
		rid, err := openVersion(db, r)
		if err != nil {
			web.Error(w, err.Error(), web.StatusNotFound)
			return
		}
		on := r.FormValue("on") == "1"
		if owner := r.FormValue("owner"); owner != "" && s.Table == bulletSection.Table {
			col := bulletParent["experiences"]
			if r.FormValue("parent") == "education" {
				col = bulletParent["education"]
			}
			setArchivedWhere(db, rid, s.Table, col, owner, on)
			back(w, r)
			return
		}
		setArchivedAll(db, rid, s.Table, on)
		if bulletParent[s.Table] != "" {
			// the bullet points under the rows just written, and only those: a job's heading
			// does not reach the bullets of a study
			for _, b := range bulletsUnder(db.table(bulletSection.Table), s.Table) {
				setTick(db, rid, bulletSection.Table, b["id"], on)
			}
		}
		back(w, r)
	})

	// The page-wide tick-all: the same write, across every table a tick reaches, so "tick
	// everything" is one action instead of one per category. The editor no longer offers it.
	mux.HandleFunc("POST /entries/visible-all", func(w *web.Response, r *web.Request) {
		rid, err := openVersion(db, r)
		if err != nil {
			web.Error(w, err.Error(), web.StatusNotFound)
			return
		}
		on := r.FormValue("on") == "1"
		for _, t := range poolTickTables() {
			setArchivedAll(db, rid, t, on)
		}
		back(w, r)
	})

	// The state of the whole pool as a bare word, the face the page-wide tick-all would show.
	mux.HandleFunc("GET /pool-state", func(w *web.Response, r *web.Request) {
		rid, _ := openVersion(db, r)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte(poolTickState(db, rid)))
	})

	// Dragging a row writes the whole visible order in one go, which is simpler to reason
	// about than nudging neighbours and cannot leave two rows sharing a position. With a version
	// open the order is that version's, and the rows and every other version are left alone.
	mux.HandleFunc("POST /entries/{table}/reorder", func(w *web.Response, r *web.Request) {
		s, ok := sectionFor(r.PathValue("table"))
		if !ok {
			web.Error(w, "unknown section", web.StatusNotFound)
			return
		}
		rid, err := openVersion(db, r)
		if err != nil {
			web.Error(w, err.Error(), web.StatusNotFound)
			return
		}
		if rid != "" {
			reorderIn(db, rid, s.Table, strings.Split(r.FormValue("ids"), ","))
			w.WriteHeader(web.StatusNoContent)
			return
		}
		// a deliberate drag switches this list to manual order for good
		setSetting(db, "manual_order."+s.Table, "1")
		for i, id := range strings.Split(r.FormValue("ids"), ",") {
			if _, err := strconv.Atoi(id); err != nil {
				continue
			}
			if row := db.row(s.Table, id); row != nil {
				row["pos"] = strconv.Itoa(i)
			}
		}
		w.WriteHeader(web.StatusNoContent)
	})

	mux.HandleFunc("POST /entries/{table}/{id}/delete", func(w *web.Response, r *web.Request) {
		s, ok := sectionFor(r.PathValue("table"))
		if !ok {
			web.Error(w, "unknown section", web.StatusNotFound)
			return
		}
		db.remove(s.Table, r.PathValue("id"))
		db.dropItems("", s.Table, r.PathValue("id"))
		back(w, r)
	})

	mux.HandleFunc("GET /profile", func(w *web.Response, r *web.Request) {
		web.Redirect(w, r, "/?tab=profile", web.StatusMovedPermanently)
	})

	mux.HandleFunc("POST /profile", func(w *web.Response, r *web.Request) {
		r.ParseForm()
		for _, f := range profileFields {
			v := strings.TrimSpace(r.FormValue(f.Name))
			// an optional field nobody has filled in stays out of the document altogether
			if _, has := db.Profile[f.Name]; !has && v == "" && slices.Contains(optionalProfileCols, f.Name) {
				continue
			}
			db.Profile[f.Name] = v
		}
		db.Profile["updated_at"] = now()
		web.Redirect(w, r, "/?tab=profile", web.StatusSeeOther)
	})

	// The eye beside a personal detail. Like the eye of an entry it belongs to the open saved
	// version, or with none open to the full list, which a new version starts from.
	mux.HandleFunc("POST /profile/visible", func(w *web.Response, r *web.Request) {
		field := r.FormValue("field")
		if !slices.ContainsFunc(profileFields, func(f Field) bool { return f.Name == field }) {
			web.Error(w, "unknown field", web.StatusNotFound)
			return
		}
		rid, err := openVersion(db, r)
		if err != nil {
			web.Error(w, err.Error(), web.StatusNotFound)
			return
		}
		into := hiddenFrom(db, rid)
		setProfileHidden(into, field, r.FormValue("on") == "")
		if rid != "" {
			into["updated_at"] = now()
		}
		back(w, r)
	})

	// The one handler the browser genuinely changed: there is no multipart upload and no
	// io.ReadAll of a file handle. app.js reads the picked file with FileReader and posts it
	// base64 in an ordinary form field, so the same three crop numbers still drive the same
	// preparePhoto, and what you framed is still what gets cropped.
	mux.HandleFunc("POST /profile/photo", func(w *web.Response, r *web.Request) {
		raw, err := base64.StdEncoding.DecodeString(r.FormValue("photo"))
		if err != nil || len(raw) == 0 {
			fail(w, errPhotoRead)
			return
		}
		crop := Crop{OffX: 0.5, OffY: 0.28, Zoom: 1}
		if v, err := strconv.ParseFloat(r.FormValue("offx"), 64); err == nil {
			crop.OffX = v
		}
		if v, err := strconv.ParseFloat(r.FormValue("offy"), 64); err == nil {
			crop.OffY = v
		}
		if v, err := strconv.ParseFloat(r.FormValue("zoom"), 64); err == nil {
			crop.Zoom = v
		}
		raw, err = normalizePhoto(raw)
		if err != nil {
			fail(w, err)
			return
		}
		jpg, err := preparePhoto(raw, crop, 600)
		if err != nil {
			fail(w, err)
			return
		}
		db.Photo = base64.StdEncoding.EncodeToString(jpg)
		web.Redirect(w, r, "/?tab=profile", web.StatusSeeOther)
	})

	// Removing the picture empties it from the document itself, not just from the CV: the browser
	// copy and every later export carry no picture, and no template has one to draw.
	mux.HandleFunc("POST /profile/photo/remove", func(w *web.Response, r *web.Request) {
		db.Photo = ""
		back(w, r)
	})

	mux.HandleFunc("GET /photo", func(w *web.Response, r *web.Request) {
		img := db.photoBytes()
		if len(img) == 0 {
			img = placeholderPhoto()
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(img)
	})

	registerSavedRoutes(mux, db)

	// Settings and help live in dialogs on the main screen rather than pages of their own, so
	// nothing takes you away from the resume you are looking at. The old URLs still resolve.
	mux.HandleFunc("GET /settings", func(w *web.Response, r *web.Request) {
		web.Redirect(w, r, "/", web.StatusSeeOther)
	})
	mux.HandleFunc("GET /help", func(w *web.Response, r *web.Request) {
		web.Redirect(w, r, "/", web.StatusSeeOther)
	})
	mux.HandleFunc("POST /settings", func(w *web.Response, r *web.Request) {
		setSetting(db, "out_dir", strings.TrimSpace(r.FormValue("out_dir")))
		back(w, r)
	})

	// The template and the accent are settings for the live pool preview, but a saved version
	// remembers its own: the lookform carries the open version's id in a hidden "resume" field, and
	// setLook is the one place both routes dispatch through, so neither can forget it.
	mux.HandleFunc("POST /template", func(w *web.Response, r *web.Request) {
		key := r.FormValue("key")
		if _, ok := templates[key]; !ok {
			web.Error(w, "unknown template", web.StatusNotFound)
			return
		}
		if err := setLook(db, r, "default_template", "template", key); err != nil {
			fail(w, err)
			return
		}
		back(w, r)
	})

	// The language the CV is printed in. For now it is the one setting; a saved version keeps its
	// own through the same setLook once the editor works inside a version.
	mux.HandleFunc("POST /lang", func(w *web.Response, r *web.Request) {
		code := r.FormValue("lang")
		if _, ok := cvLanguageNames[code]; !ok {
			web.Error(w, "unknown language", web.StatusNotFound)
			return
		}
		if err := setLook(db, r, "lang", "lang", code); err != nil {
			fail(w, err)
			return
		}
		back(w, r)
	})

	mux.HandleFunc("POST /look", func(w *web.Response, r *web.Request) {
		if err := setLook(db, r, "accent", "accent", r.FormValue("accent")); err != nil {
			fail(w, err)
			return
		}
		back(w, r)
	})

	// One yes/no for the photo, per saved version like the accent. A template that draws no
	// photo ignores it; the flag is the answer, not the layout.
	mux.HandleFunc("POST /photo", func(w *web.Response, r *web.Request) {
		on := "0"
		if r.FormValue("on") == "1" {
			on = "1"
		}
		if err := setLook(db, r, "show_photo", "show_photo", on); err != nil {
			fail(w, err)
			return
		}
		back(w, r)
	})

	// The order of the sections below the profile, as the sidebar was dragged or moved with the
	// keys. Per saved version like the accent and the photo, through the same setLook; with no
	// version open it is the default order a new version starts from.
	mux.HandleFunc("POST /order", func(w *web.Response, r *web.Request) {
		order := railOrder(r.FormValue("order"))
		if err := setLook(db, r, "order", "order", strings.Join(order, ",")); err != nil {
			fail(w, err)
			return
		}
		back(w, r)
	})

	// The theme moves round light, dark and the system's. The system's is no setting at all, which
	// is also what a new visitor has.
	mux.HandleFunc("POST /theme", func(w *web.Response, r *web.Request) {
		switch themeMode(db) {
		case "light":
			setSetting(db, "theme", "dark")
		case "dark":
			delete(db.Settings, "theme")
		default:
			setSetting(db, "theme", "light")
		}
		back(w, r)
	})

	// The browser tells the Go side what the operating system is set to, once, before the first
	// render. Nothing is stored: it lands in a field the document does not carry.
	mux.HandleFunc("POST /theme/system", func(w *web.Response, r *web.Request) {
		if v := r.FormValue("theme"); v == "dark" || v == "light" {
			db.SystemTheme = v
		}
		w.WriteHeader(204)
	})

	return mux
}

// editorPage draws the editor: the full list when resumeID is "", or the saved version it
// names, whose ticks, look and order are then the ones shown and the ones every write changes.
func editorPage(w *web.Response, r *web.Request, db *Store, resumeID string) {
	want := r.URL.Query().Get("tab")
	active, ok := sectionFor(want)
	if ok && active.Hidden {
		// a list edited on its partner's screen: the old address of one lands there
		for _, s := range sections {
			if s.With == active.Table {
				active, want = s, s.Table
			}
		}
	}
	onProfile := want == "profile"
	if !ok && !onProfile {
		onProfile = true // personal details are the first thing anyone fills in
	}

	// Personal details are a single row rather than a list, so they get a tab rather than
	// a page of their own.
	tabs := railTabs(db, resumeID)
	// Here is the start of every link that stays in the same place: the full list, or the
	// version open in the editor.
	here, pdfURL := "/?", "/pdf"
	tmpl, accent, lang := getSetting(db, "default_template"), getSetting(db, "accent"), getSetting(db, "lang")
	var resume map[string]string
	if resumeID != "" {
		resume = db.row("resumes", resumeID)
		here, pdfURL = "/?resume="+resumeID+"&", "/saved/"+resumeID+"/pdf"
		tmpl, accent, lang = resume["template"], resume["accent"], cleanLang(resume["lang"])
	}
	saved := rowsOf(db, "resumes", byCreated)
	data := map[string]any{
		"OutDir": getSetting(db, "out_dir"), "Version": version,
		"Templates": TemplateList(), "Template": tmpl,
		"Accents": accents, "Accent": accent,
		"CVLanguages": cvLanguageOptions(), "CVLanguage": lang,
		"ShowPhoto": showPhoto(db, resumeID),
		"Tabs":      tabs, "Active": want, "Profile": onProfile, "PDF": pdfURL,
		"Saved": saved, "Empty": map[string]string{}, "PDFName": pdfName(db),
		"Resume": resume, "RID": resumeID, "Here": here,
	}
	if onProfile {
		data["Active"] = "profile"
		data["Fields"], data["Row"], data["Hide"] = profileFields, db.Profile, hiddenFrom(db, resumeID)
		data["HasPhoto"] = len(db.Photo) > 0
		data["ExtraLines"], data["ExtraSection"] = asTicked(db, resumeID, extraLines.Table, rowsIn(db, resumeID, "extra_lines")), extraLines
		render(w, r, db, "app.gohtml", data)
		return
	}

	rows := asTicked(db, resumeID, active.Table, rowsIn(db, resumeID, active.Table))
	jobs := rowsIn(db, resumeID, "experiences")
	if active.Table == "bullets" {
		// a bullet on its own says nothing; show the job it belongs to
		role := map[string]string{}
		for _, j := range jobs {
			role[j["id"]] = j["role"]
		}
		for _, b := range rows {
			b["_meta"] = role[b["experience_id"]]
		}
	}
	data["Section"], data["Experiences"] = active, jobs
	if bulletParent[active.Table] != "" {
		data["Bullets"] = asTicked(db, resumeID, "bullets", rowsIn(db, resumeID, "bullets"))
	}
	// A paired screen carries its partner's list too, as a second group under the first. Each
	// group keeps its own add, show and reorder. The shorter list goes on top: people hold two
	// or three languages against a dozen skills, and a licence or two against many certificates.
	groups := []group{{active, rows}}
	if active.With != "" {
		if with, ok := sectionFor(active.With); ok {
			g := group{with, asTicked(db, resumeID, with.Table, rowsIn(db, resumeID, with.Table))}
			if with.Table == "languages" {
				groups = []group{g, groups[0]}
			} else {
				groups = append(groups, g)
			}
		}
	}
	data["Groups"] = groups
	render(w, r, db, "app.gohtml", data)
}

// group is one list on a section's screen: its section and its rows.
type group struct {
	S    Section
	Rows []map[string]string
}

// row is what one row of a list shows: the name, a word of context beside it, and for a job, a
// study or anything else with more to say, a second line. Dots are its bullet points, true for
// one on the resume; More counts those past the eighth.
type row struct {
	What, Beside, Line2 string
	Two                 bool
	Dots                []bool
	More                int
	Bullets, Hidden     int // every bullet point, and those of them hidden
}

// rowView reads a row of any list the way its section wants it shown. A section without dates
// or bullet points shows on its second line what it has instead.
func rowView(table string, r map[string]string, bullets any) row {
	v := row{}
	switch table {
	case "experiences", "education":
		v.What, v.Beside = r["role"], r["org"]
		if table == "education" {
			v.What, v.Beside = r["program"], r["institution"]
		}
		v.Two, v.Line2 = true, editorSpan(r)
		for i, b := range bulletsOwnedBy(bullets, table, r["id"]) {
			v.Bullets++
			if b["archived"] == "1" {
				v.Hidden++
			}
			if i >= 8 {
				v.More++
			} else {
				v.Dots = append(v.Dots, b["archived"] != "1")
			}
		}
	case "activities":
		v.What, v.Beside, v.Two = r["title"], r["org"], true
		dates := ""
		if r["date_start"] != "" || r["date_end"] != "" || r["is_current"] == "1" {
			dates = editorSpan(r)
		}
		v.Line2 = joinNonEmpty(" · ", r["role"], dates)
		if v.Line2 == "" {
			v.Line2 = wordCount(r["body"])
		}
	case "descriptions":
		v.What, v.Two, v.Line2 = r["label"], true, wordCount(r["body"])
	case "licences":
		v.What = r["name"]
		until := ""
		if r["expires"] != "" {
			until = "Valid until " + editorDate(r["expires"])
		}
		v.Beside = joinNonEmpty(" · ", r["issuer"], until)
	case "certificates":
		v.What, v.Beside = r["name"], r["year"]
	case "languages":
		v.What, v.Beside = r["name"], r["level"]
	default:
		v.What = r["name"]
	}
	return v
}

// editorDate is a stored date the way the editor shows it, in English whatever the CV language:
// "Sep 2016", or the year alone.
func editorDate(v string) string {
	if len(v) == 7 && v[4] == '-' {
		if m, err := strconv.Atoi(v[5:]); err == nil && m >= 1 && m <= 12 {
			return []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}[m-1] + " " + v[:4]
		}
	}
	return v
}

// editorSpan is the period of a job, a study or an activity on its row: "Sep 2016 to now".
func editorSpan(r map[string]string) string {
	from, to := editorDate(r["date_start"]), editorDate(r["date_end"])
	if r["is_current"] == "1" {
		to = "now"
	}
	if from == "" && to == "" {
		return "No dates"
	}
	if from == "" {
		from = "No start"
	}
	if to == "" {
		to = "no end"
	}
	return from + " to " + to
}

// wordCount is the length of a text in words, for a row that has a text and no dates: "112
// words", or "" for none.
func wordCount(s string) string {
	switch n := len(strings.Fields(s)); n {
	case 0:
		return ""
	case 1:
		return "1 word"
	default:
		return strconv.Itoa(n) + " words"
	}
}

// maxPos is SELECT IFNULL(MAX(pos),-1) FROM table: -1 for an empty list, so the first row
// added lands at 0.
func maxPos(db *Store, table string) int {
	n := -1
	for _, r := range db.table(table) {
		if p := atoi(r["pos"]); p > n {
			n = p
		}
	}
	return n
}

// setLook writes a template or accent choice to the saved version open in the editor, or to
// the settings default when no version is open (the live pool preview, and the starting
// point for the next version you save). r carries which one in a hidden "resume" field, and both
// POST /template and POST /look route through here so neither can write to the wrong place.
func setLook(db *Store, r *web.Request, settingsKey, resumesCol, value string) error {
	if id := r.FormValue("resume"); id != "" {
		row := db.row("resumes", id)
		if row == nil {
			return fmt.Errorf("no such saved version %s", id)
		}
		row[resumesCol], row["updated_at"] = value, now()
		return nil
	}
	return setSetting(db, settingsKey, value)
}

// formValue converts one HTML form value to what the column wants. Checkboxes are absent
// when unticked, and pos must be a number even when the field is left blank.
func formValue(r *web.Request, col string) string {
	switch col {
	case "archived", "is_current":
		if r.FormValue(col) != "" {
			return "1"
		}
		return "0"
	case "pos":
		return strconv.Itoa(atoi(r.FormValue(col)))
	case "experience_id", "education_id":
		// blank stays blank: a job's bullet has no study and a study's bullet has no job
		if strings.TrimSpace(r.FormValue(col)) == "" {
			return ""
		}
		return strconv.Itoa(atoi(r.FormValue(col)))
	case "date_start", "date_end", "expected_end", "expires":
		// a month select plus a year field, not <input type="date">, because the browser
		// renders that in the reader's own locale, and a resume never shows
		// a day anyway. Year alone is a valid date here (education often only has one).
		y := strings.TrimSpace(r.FormValue(col + "_y"))
		m := strings.TrimSpace(r.FormValue(col + "_m"))
		if y == "" {
			return ""
		}
		if m == "" {
			return y
		}
		return y + "-" + m
	}
	return strings.TrimSpace(r.FormValue(col))
}

// oneLine folds any line break into a single space and collapses the run of whitespace that
// leaves behind, so a value pasted out of a document arrives as the one line the renderer will
// draw it as rather than being silently cut at the first newline.
func oneLine(v string) string {
	if !strings.ContainsAny(v, "\r\n") {
		return v
	}
	return strings.Join(strings.Fields(v), " ")
}

const errBlankExtraLine = appErr("fill in a field name, a value, or both")

// theme is the theme in force: what the user picked, or the operating system's preference while
// the choice is the system's. An empty setting is that choice, so a first visit follows the
// machine.
func theme(db *Store) string {
	if t := getSetting(db, "theme"); t != "" {
		return t
	}
	if db.SystemTheme == "dark" {
		return "dark"
	}
	return "light"
}

// themeMode is the choice behind the theme: light, dark, or system while none is made.
func themeMode(db *Store) string {
	if t := getSetting(db, "theme"); t == "light" || t == "dark" {
		return t
	}
	return "system"
}

func render(w *web.Response, r *web.Request, db *Store, name string, data map[string]any) {
	data["Theme"] = theme(db)
	data["ThemeMode"] = themeMode(db)
	data["Path"] = r.URL.RequestURI()
	data["OnSettings"] = r.URL.Path == "/settings"
	data["OnHelp"] = r.URL.Path == "/help"
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tpl.ExecuteTemplate(w, name, data); err != nil {
		fmt.Println("template:", err)
	}
}

// fail turns the store's own message into something a person can act on. A raw
// "CHECK constraint failed: length(trim(body)) > 0" is accurate and useless; the column name
// is the only part worth keeping, and only as the field it belongs to.
func fail(w *web.Response, err error) { failIn(w, "", err) }

// failIn is fail for a write to one table, which may word a column its own way: the text of a
// profile text and the text of a bullet point are both "body".
func failIn(w *web.Response, table string, err error) {
	msg := fmt.Sprint(err)
	if col, ok := constraintColumn(msg); ok {
		msg = friendlyIn[table+"."+col]
		if msg == "" {
			msg = friendly[col]
		}
		if msg == "" {
			msg = strings.ReplaceAll(col, "_", " ") + " cannot be empty"
		}
	}
	web.Error(w, msg, web.StatusBadRequest)
}

var friendly = map[string]string{
	"body":        "A bullet point needs some text",
	"label":       "A field needs a name",
	"value":       "This needs a value",
	"role":        "A job needs a role",
	"org":         "A job needs an employer",
	"name":        "This needs a name",
	"title":       "This needs a title",
	"program":     "A study needs a programme",
	"institution": "A study needs an institution",
	"job_title":   "Give this version a name",
}

// friendlyIn words a column for one table, ahead of friendly's wording for the column everywhere.
var friendlyIn = map[string]string{
	"descriptions.body":  "A profile text needs some text",
	"descriptions.label": "A profile text needs a label",
}

// constraintColumn pulls the column out of "CHECK constraint failed: length(trim(x)) > 0"
// and out of "NOT NULL constraint failed: table.x".
func constraintColumn(msg string) (string, bool) {
	if i := strings.Index(msg, "length(trim("); i >= 0 {
		rest := msg[i+len("length(trim("):]
		if j := strings.Index(rest, ")"); j > 0 {
			return rest[:j], true
		}
	}
	if i := strings.Index(msg, "NOT NULL constraint failed: "); i >= 0 {
		rest := msg[i+len("NOT NULL constraint failed: "):]
		if j := strings.LastIndex(rest, "."); j >= 0 {
			return strings.Fields(rest[j+1:])[0], true
		}
	}
	return "", false
}

// back returns to where the form was submitted from. A call from the page does not want a
// redirect at all: it re-reads the editor itself, so an empty 204 keeps it cheap. resumePost sets
// X-Requested-With for exactly this reason, so this test reads the same as it did over HTTP.
func back(w *web.Response, r *web.Request) {
	if r.Header.Get("Sec-Fetch-Mode") == "cors" || r.Header.Get("X-Requested-With") != "" {
		w.WriteHeader(web.StatusNoContent)
		return
	}
	to := r.FormValue("back")
	if to == "" {
		to = "/"
	}
	web.Redirect(w, r, to, web.StatusSeeOther)
}
