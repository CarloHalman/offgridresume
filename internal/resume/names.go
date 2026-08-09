package resume

import (
	"strings"

	"offgridresume/internal/web"
)

// Renamable section names, in named sets. A Dutch resume needs "Talen" where an English one
// says "Languages", and someone who keeps both wants to switch a resume between the two
// rather than commit every version to one language.
//
// DISPLAY LAYER ONLY. An override changes what is DRAWN, never what is STORED: every table
// name, every field key, every route and every Section.Table in ui.go stays English forever.
// A name set is nothing more than a lookup from one of those English keys to a replacement
// string, read at render time. Blank is the normal case for an override, not an error, and
// means "use the built-in English word for this key".
//
// Storage: sets live in the pool table "name_sets", a row per set shaped like every other row
// in this document, a flat map[string]string with one column per override: "h:<table>" for a
// section's own heading and "f:<table>:<field>" for one of its fields' labels (headingKey and
// fieldKey below build those columns). The built-in set is not a row at all: id "" always
// means it, so the same machinery that edits a real set cannot reach it, and a document
// written before this feature loads with every resume already pointing at "" (the Go zero
// value for a map key that plain does not exist), which is exactly the built-in set. There is
// nothing to migrate.
//
// A resume remembers its own set the way it already remembers pin_top, its template and its
// accent (see pinnedTop and showPhoto in ui.go): a "name_set" column, written through setLook
// so the pool's default and one saved version's own choice can never land in the wrong place.

const nameSetsTable = "name_sets"

// sectionWordKey is the seven sections a name set can rename, mapped from the section's own
// Table onto the words.go key the renderer prints its heading under. The two vocabularies
// already differ in English today: this pool section is called "Profile texts" because several
// candidate paragraphs can be told apart there, but the printed page has only one and calls it
// "Profile". Keying by table rather than assuming the two strings ever match is what lets one
// override drive both without silently changing either one's built-in wording when nothing has
// been overridden. A table missing from this map is not part of the feature: certificates
// folds into the licences heading on the page and has no heading of its own to rename, and
// everything outside the `sections` registry (personal details, extra lines, bullet points)
// was never in scope (see the feature brief this shipped against).
var sectionWordKey = map[string]string{
	"descriptions": "profile",
	"experiences":  "work",
	"education":    "education",
	"licences":     "credentials",
	"skills":       "skills",
	"languages":    "languages",
	"activities":   "activities",
}

// nameableSections is `sections`, filtered to the ones sectionWordKey covers, in the registry's
// own order. That order already matches the feature's own list of seven (profile texts,
// experience, education, licences and certificates, skills, languages, activities), so nothing
// here has to re-sort it.
func nameableSections() []Section {
	var out []Section
	for _, s := range sections {
		if _, ok := sectionWordKey[s.Table]; ok {
			out = append(out, s)
		}
	}
	return out
}

func headingKey(table string) string      { return "h:" + table }
func fieldKey(table, field string) string { return "f:" + table + ":" + field }

// activeNameSet is the id of the set governing what prints: the saved version's own choice
// when one is open, the pool's default otherwise. "" means the built-in set either way, the
// same shape pinnedTop and showPhoto already use for a per-version look.
func activeNameSet(db *Store, resumeID string) string {
	if resumeID != "" {
		if resume := db.row("resumes", resumeID); resume != nil {
			return resume["name_set"]
		}
	}
	return getSetting(db, "name_set")
}

// rawHeadingOverride and rawFieldOverride are the literal text a set records for one key, or
// "" when the set is the built-in one, holds no row at all (deleted, or never existed), or
// simply leaves this key blank. "" is deliberately left unresolved here rather than falling
// back to English inside this function: the UI and the renderer already fall back to two
// different English words for the same key (sectionWordKey's own comment), and resolving here
// would erase whichever one the caller actually wanted.
func rawHeadingOverride(db *Store, setID, table string) string {
	if setID == "" {
		return ""
	}
	row := db.row(nameSetsTable, setID)
	if row == nil {
		return ""
	}
	return row[headingKey(table)]
}

func rawFieldOverride(db *Store, setID, table, field string) string {
	if setID == "" {
		return ""
	}
	row := db.row(nameSetsTable, setID)
	if row == nil {
		return ""
	}
	return row[fieldKey(table, field)]
}

// sectionHeading is what the rail, an editor screen's <h1> and a saved version's own tab print
// for one section: the active set's override, or the section's own built-in Title.
func sectionHeading(db *Store, setID string, s Section) string {
	if v := rawHeadingOverride(db, setID, s.Table); v != "" {
		return v
	}
	return s.Title
}

// resolveSection copies s with its Title and every Field's Label swapped for the active set's
// override, where it recorded one. Every place a Section already reached a template — the
// rail, an <h1>, the "field" template ranging over s.Fields for an add/edit dialog — keeps
// printing s.Title and f.Label exactly as it always did, so resolving once here, before the
// section is handed to the template, is the only change any of those templates needs.
func resolveSection(db *Store, setID string, s Section) Section {
	out := s
	out.Title = sectionHeading(db, setID, s)
	if len(s.Fields) > 0 {
		out.Fields = make([]Field, len(s.Fields))
		for i, f := range s.Fields {
			out.Fields[i] = f
			if v := rawFieldOverride(db, setID, s.Table, f.Name); v != "" {
				out.Fields[i].Label = v
			}
		}
	}
	return out
}

// renderHeadings is what Load hands the renderer: the active set's overrides, reduced to the
// words.go keys word() and atsWord() actually look up, holding only the keys that ARE
// overridden. Those two fall back to their own built-in text for every key this leaves out,
// which is what keeps a resume with no set in play, or the built-in one, drawing exactly the
// English it always has.
func renderHeadings(db *Store, setID string) map[string]string {
	if setID == "" {
		return nil
	}
	out := map[string]string{}
	for table, key := range sectionWordKey {
		if v := rawHeadingOverride(db, setID, table); v != "" {
			out[key] = v
		}
	}
	return out
}

// ---------- the screen ----------

// nameFieldRow and nameSectionRow are the reference-plus-value pair the screen shows for one
// field or one section heading: English is the fixed word beside the box, Value is what this
// set actually records, blank for the built-in set or for anything a custom set has not
// touched.
type nameFieldRow struct{ Name, English, Value string }
type nameSectionRow struct {
	Table, English, Value string
	Fields                []nameFieldRow
}

// namesForSet is one set's worth of rows for the screen: every nameable section, in the
// registry's own order, each carrying whatever this set (or "" for the built-in one) has
// recorded for it.
func namesForSet(db *Store, setID string) []nameSectionRow {
	var out []nameSectionRow
	for _, s := range nameableSections() {
		row := nameSectionRow{Table: s.Table, English: s.Title, Value: rawHeadingOverride(db, setID, s.Table)}
		for _, f := range s.Fields {
			row.Fields = append(row.Fields, nameFieldRow{
				Name: f.Name, English: f.Label, Value: rawFieldOverride(db, setID, s.Table, f.Name),
			})
		}
		out = append(out, row)
	}
	return out
}

// nameSetEdit is one block on the Section names screen: the built-in one first, always
// present and never backed by a row, then every set the user has created, oldest first.
type nameSetEdit struct {
	ID, Name string
	BuiltIn  bool
	Sections []nameSectionRow
}

func nameSetEdits(db *Store) []nameSetEdit {
	// The built-in English is not listed. It was a card of disabled boxes that filled the
	// screen, and worse than useless: shown as "the" English it implied a correct wording,
	// when a resume written for Dublin and one written for Denver want different words. It
	// still exists as the fallback every blank box uses; it is just not something to look at.
	var out []nameSetEdit
	for _, row := range rowsOf(db, nameSetsTable, byCreated) {
		out = append(out, nameSetEdit{ID: row["id"], Name: row["name"], Sections: namesForSet(db, row["id"])})
	}
	return out
}

// nameSetOption is the short form the "which set is this resume using" picker in the Look
// panel needs, on every screen rather than only the Section names one.
type nameSetOption struct{ ID, Name string }

func nameSetOptions(db *Store) []nameSetOption {
	var out []nameSetOption
	for _, row := range rowsOf(db, nameSetsTable, byCreated) {
		out = append(out, nameSetOption{row["id"], row["name"]})
	}
	return out
}

const errNoSetName = appErr("give this set a name")

// ---------- the routes ----------

func registerNameRoutes(mux *web.Mux, db *Store) {
	// Create a new set. It starts as a copy of the built-in one: every override is seeded
	// with the English word it stands in for, so the screen opens full of text ready to edit
	// rather than empty boxes — "nothing is blank on arrival" for a freshly made set, the same
	// promise a freshly saved version's tick list gets from the pool it was copied out of. A
	// blank box the user later clears by hand still falls back to English exactly as it would
	// for any other set: rawHeadingOverride and rawFieldOverride do not care how a value got
	// to be blank.
	mux.HandleFunc("POST /names", func(w *web.Response, r *web.Request) {
		name := strings.TrimSpace(r.FormValue("name"))
		if name == "" {
			fail(w, errNoSetName)
			return
		}
		// A new set starts empty, not seeded with the English words. Every box shows the
		// English word it would replace as its placeholder, so nothing is hidden, and a box
		// left alone keeps that word rather than holding a copy of it that has to be kept in
		// step by hand.
		vals := map[string]string{"name": name}
		if _, err := db.insert(nameSetsTable, vals); err != nil {
			fail(w, err)
			return
		}
		back(w, r)
	})

	// Save every override for one set in a single submit: the screen carries all seven
	// sections and their fields in one form, so writing them is one call rather than one per
	// box. Every key is written, blank or not, which is what lets clearing a box actually
	// return that heading or label to the English fallback rather than leaving the old value
	// in place because the box "didn't change".
	mux.HandleFunc("POST /names/{id}", func(w *web.Response, r *web.Request) {
		id := r.PathValue("id")
		if db.row(nameSetsTable, id) == nil {
			web.NotFound(w, r)
			return
		}
		r.ParseForm()
		vals := map[string]string{}
		for _, s := range nameableSections() {
			vals[headingKey(s.Table)] = strings.TrimSpace(r.FormValue(headingKey(s.Table)))
			for _, f := range s.Fields {
				vals[fieldKey(s.Table, f.Name)] = strings.TrimSpace(r.FormValue(fieldKey(s.Table, f.Name)))
			}
		}
		if err := db.update(nameSetsTable, id, vals); err != nil {
			fail(w, err)
			return
		}
		back(w, r)
	})

	mux.HandleFunc("POST /names/{id}/rename", func(w *web.Response, r *web.Request) {
		id := r.PathValue("id")
		name := strings.TrimSpace(r.FormValue("name"))
		if name == "" {
			fail(w, errNoSetName)
			return
		}
		if err := db.update(nameSetsTable, id, map[string]string{"name": name}); err != nil {
			fail(w, err)
			return
		}
		back(w, r)
	})

	// Deleting a set cannot strand a version that pointed at it: every resume, and the pool
	// default, that named this set falls back to the built-in one. rawHeadingOverride and
	// rawFieldOverride already treat a missing row as "no override" on their own — the general
	// case, since an id that points at nothing behaves exactly like "" — so this is belt and
	// braces for the stored choice itself, so the picker does not go on showing a deleted set
	// as selected. The same reasoning removing a job's bullets already follows for a different
	// cascade (Store.remove).
	mux.HandleFunc("POST /names/{id}/delete", func(w *web.Response, r *web.Request) {
		id := r.PathValue("id")
		db.remove(nameSetsTable, id)
		if getSetting(db, "name_set") == id {
			setSetting(db, "name_set", "")
		}
		for _, resume := range db.Resumes {
			if resume["name_set"] == id {
				resume["name_set"] = ""
			}
		}
		back(w, r)
	})

	// Which set the pool preview, or one open saved version, uses. Routed through the same
	// setLook every other per-version look choice (template, accent, photo, pin) already
	// goes through, so this cannot land in the wrong place either.
	mux.HandleFunc("POST /names/active", func(w *web.Response, r *web.Request) {
		id := r.FormValue("key")
		if id != "" && db.row(nameSetsTable, id) == nil {
			web.Error(w, "unknown name set", web.StatusNotFound)
			return
		}
		if err := setLook(db, r, "name_set", "name_set", id); err != nil {
			fail(w, err)
			return
		}
		back(w, r)
	})
}
