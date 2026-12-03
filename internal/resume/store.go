package resume

// The storage document, and the row access every handler goes through.
//
// One JSON document holds everything: the career pool, the saved versions, the settings and
// the photo. One array per section, each row keeping id, pos and archived.
//
// Format 3 adds, against format 2:
//   - experiences: body, a short text beside or instead of the bullet points.
//   - education: body, is_current, and bullet points of its own. A bullet belongs to a job
//     through experience_id or to a study through education_id; the other one is "".
//   - activities: role, org, date_start, date_end, is_current, beside the title and body.
//   - profile: street and postcode, optional (see optionalProfileCols).
//   - resumes: description, lang and order. settings: lang and order, the defaults a new
//     saved version starts from.
//   - pin_top is gone: a pinned version has the credentials first in its order.
//   - name sets are gone: the CV language takes their place.
// Every date field holds "YYYY-MM" or a bare "YYYY", stored as typed.
//
// Format 4 adds, against format 3:
//   - profile: hidden, a comma separated list of the personal details left off the resume.
//   - resumes: hidden, the same list for one saved version, so each version shows or hides
//     its own personal details. A version that has none starts from the full list's.
//   - resumes: hidden_own, the same for the own fields (extra_lines rows), as a list of ids. In
//     the full list an own field is hidden by its own archived flag, and a new version starts
//     from that.
//   - descriptions: one profile text is shown in the full list and in each version. A document
//     that shows more keeps the first and hides the rest when it loads.
//   - descriptions: headline, the line under the name. Each profile text holds its own, so a
//     version prints the headline of the text it shows. The profile no longer holds one: a
//     document that does has it copied into every text that has none, and a version that hid it
//     with its eye keeps printing none.
//   - resumes: order_ and the name of a table, the ids of its rows in that version's order, and
//     manual_order, the lists with dates a row was dragged in (see entryorder.go).
//   - extra_lines: only the value prints. A row written before format 4 with a label and a
//     value has the label folded into its value once, so it prints what it printed before.
//
// It deliberately does NOT store ResumeData. ResumeData is a view model: Job.Dates is an
// already-formatted display string and Certs, Licences and Langs are []string of rendered
// text, so persisting it loses the issuer and the expiry of a licence with no way back.
// Load builds ResumeData from this document, and the renderer never sees the storage.
//
// Every value is a string, because that is what the templates index into.
//
// The document starts with "about", a guide to itself for whoever reads the file (see guide.go).

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	xdraw "golang.org/x/image/draw"
)

// format is the document version. It costs one line now and saves a guessing game the first
// time the shape changes.
const format = 4

// poolTables is every table a row can be added to, which is the registry's tables plus the
// two edited through another screen.
var poolTables = []string{"descriptions", "experiences", "bullets", "education", "certificates",
	"skills", "licences", "languages", "activities", "extra_lines"}

// Store is the whole of a user's data. It is what goes into IndexedDB and what an export
// writes to a file they own.
type Store struct {
	Format   int                            `json:"format"`
	Profile  map[string]string              `json:"profile"`
	Photo    string                         `json:"photo"` // base64 JPEG, "" when none
	Tables   map[string][]map[string]string `json:"tables"`
	Resumes  []map[string]string            `json:"resumes"`
	Items    []map[string]string            `json:"resume_items"` // resume_id, kind, item_id, pos, override
	Settings map[string]string              `json:"settings"`
	Seq      map[string]int                 `json:"seq"` // next id per table

	// SystemTheme is what the browser reports for prefers-color-scheme, and it is the theme in
	// force until the user picks one. It is deliberately not part of the document: it describes
	// the machine looking at the resume, not the resume, so an export carried to a second
	// machine has no business telling that machine what its colours are.
	SystemTheme string `json:"-"`

	// Note is what loading had to leave out, for the page to say once: a picture that could not
	// be read. It is not part of the document either.
	Note string `json:"-"`
}

// profileCols are the fields of the single profile row.
var profileCols = []string{"id", "full_name", "city", "country", "phone", "email",
	"linkedin", "website", "extras", "hidden", "updated_at"}

// optionalProfileCols are profile fields a document carries only once something wrote them.
// A street address is more personal data than most CVs need, so a document that never
// collected one does not hold the key at all, not even blank.
var optionalProfileCols = []string{"street", "postcode"}

// cvLanguages are the languages a CV can be printed in, stored as these codes. The first is
// the default.
var cvLanguages = []string{"en", "nl", "fr", "de", "es", "it", "pt"}

// orderKeys are the sections whose place on the page can change, in their default order.
// Personal details and the profile text always come first and are never in an order.
// Licences stands for the one credentials block, certificates included.
var orderKeys = []string{"experiences", "education", "licences", "skills", "languages", "activities"}

// defaultSettings are what a fresh document starts with.
var defaultSettings = map[string]string{
	"out_dir": "", "show_photo": "1",
	"default_template": "double", "accent": defaultAccent,
	"lang": cvLanguages[0], "order": strings.Join(orderKeys, ","),
}

func NewStore() *Store {
	s := &Store{Format: format, Profile: map[string]string{}, Tables: map[string][]map[string]string{},
		Resumes: []map[string]string{}, Items: []map[string]string{}, Settings: map[string]string{},
		Seq: map[string]int{}}
	for _, c := range profileCols {
		s.Profile[c] = ""
	}
	s.Profile["id"] = "1"
	s.Profile["hidden"] = strings.Join(optionalProfileCols, ",")
	s.normalise()
	return s
}

// LoadStore reads a document back. An empty or unreadable one starts you empty rather than
// failing, because there is no server to report the failure to and a blank editor is a state
// the user can act on.
func LoadStore(data []byte) (*Store, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return NewStore(), nil
	}
	var s Store
	if err := json.Unmarshal(data, &s); err != nil {
		return NewStore(), err
	}
	adoptFormat1(&s, data)
	if err := s.noEmptyRows(); err != nil {
		return NewStore(), err
	}
	if s.Profile == nil {
		s.Profile = map[string]string{}
	}
	// A picture that cannot be drawn would stop every render of the page, so it is left out and
	// the rest of the document loads.
	if s.Photo != "" && !jpegReadable(s.Photo) {
		s.Photo = ""
		s.Note = "The picture in this resume could not be read, so it was left out. Everything else is loaded."
	}
	s.normalise()
	return &s, nil
}

// noEmptyRows refuses a document with a row that is null rather than an object: every reader
// below writes into a row, and a missing one would stop the program.
func (s *Store) noEmptyRows() error {
	lists := map[string][]map[string]string{"resumes": s.Resumes, "resume_items": s.Items}
	for name, rows := range s.Tables {
		lists["tables."+name] = rows
	}
	for name, rows := range lists {
		if slices.ContainsFunc(rows, func(r map[string]string) bool { return r == nil }) {
			return fmt.Errorf("a row of %s is null", name)
		}
	}
	return nil
}

// maxStoredPixels is the most a stored picture may claim to hold. Decoding more would take
// seconds, so a header that claims more is refused unread, as a picture that cannot be read is.
const maxStoredPixels = 40_000_000

// jpegReadable reports whether a stored picture is a JPEG the PDF can carry: base64 that
// decodes, a header the PDF writer reads, a size within maxStoredPixels, and an image that
// decodes to the end.
func jpegReadable(b64 string) bool {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return false
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return false
	}
	switch cfg.ColorModel {
	case color.GrayModel, color.YCbCrModel, color.CMYKModel:
	default:
		return false
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width*cfg.Height > maxStoredPixels {
		return false
	}
	_, err = jpeg.Decode(bytes.NewReader(raw))
	return err == nil
}

// ErrNotExport is what LoadExport answers for a file that is not an OffGridResume export.
var ErrNotExport = errors.New("it has no format and tables, so it is not an export")

// LoadExport reads a file the user picked to import. LoadStore is forgiving on purpose, since a
// blank editor is a fair start, but the same forgiveness applied to an import turns any file
// into an empty document. So here the file must be a JSON object with a numeric format and a
// tables object, and anything else is refused with no store returned, so the caller has
// nothing to swap in.
func LoadExport(data []byte) (*Store, error) {
	var probe struct {
		Format *float64        `json:"format"`
		Tables json.RawMessage `json:"tables"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, err
	}
	tables := bytes.TrimSpace(probe.Tables)
	if probe.Format == nil || len(tables) == 0 || tables[0] != '{' {
		return nil, ErrNotExport
	}
	return LoadStore(data)
}

// normalise fills in what an older or hand-written document may be missing, so every reader
// below can assume the maps exist.
func (s *Store) normalise() {
	from := s.Format
	s.Format = format
	if s.Tables == nil {
		s.Tables = map[string][]map[string]string{}
	}
	if s.Settings == nil {
		s.Settings = map[string]string{}
	}
	if s.Seq == nil {
		s.Seq = map[string]int{}
	}
	if s.Resumes == nil {
		s.Resumes = []map[string]string{}
	}
	if s.Items == nil {
		s.Items = []map[string]string{}
	}
	for _, c := range profileCols {
		if _, ok := s.Profile[c]; !ok {
			s.Profile[c] = ""
		}
	}
	for k, v := range defaultSettings {
		if _, ok := s.Settings[k]; !ok {
			s.Settings[k] = v
		}
	}
	for _, t := range append(append([]string{}, poolTables...), "resumes") {
		if t != "resumes" && s.Tables[t] == nil {
			s.Tables[t] = []map[string]string{}
		}
		if s.Seq[t] < s.maxID(t)+1 {
			s.Seq[t] = s.maxID(t) + 1
		}
	}
	s.comeForward(from)
}

// format1 is the shape of a document written by 0.1.0, where the two lists and the column
// joining them still carried the older names.
type format1 struct {
	Resumes []map[string]string `json:"cvs"`
	Items   []map[string]string `json:"cv_items"`
}

// adoptFormat1 carries a 0.1.0 export forward. An export is the only durable copy a user has,
// so a rename that silently emptied every file already written would take their saved versions
// with it. The keys are read again under their old names and moved across, including the
// per-item column that pointed at the resume.
func adoptFormat1(s *Store, data []byte) {
	if len(s.Resumes) > 0 || len(s.Items) > 0 {
		return
	}
	var old format1
	if json.Unmarshal(data, &old) != nil {
		return
	}
	s.Resumes = old.Resumes
	s.Items = old.Items
	for _, it := range s.Items {
		if v, ok := it["cv_id"]; ok {
			it["resume_id"] = v
			delete(it, "cv_id")
		}
	}
}

// retiredTemplates maps the keys dropped at 0.19.0 onto what replaced
// them. `split`, the photoless two column layout, is gone entirely: it was the double column
// with the photo switched off, which that template already reclaims the space for.
var retiredTemplates = map[string]string{"sidebar": "double", "split": "double", "column": "single"}

// comeForward carries an older document forward. One exported by an earlier version can point
// at two things this one no longer has, and they fail in opposite ways:
//
//   - A template key that was dropped. Loud: the version does not fall back to anything, it
//     fails to render at all.
//   - An accent retired at 0.18.0. Quiet, which is why it survived so long: the hex still
//     parses and still prints, but no swatch in the picker matches it, so the row of colours
//     comes up with none of them marked and no way to tell what the page is using.
//
// A document older than format 3 is carried through adoptFormat2 first. Beyond that there is no
// schema to alter: a key that is not in the document reads as the zero value already. The
// language and the order are checked on every load, because a hand edited file can hold any
// string there and the renderer should only ever see one it knows.
func (s *Store) comeForward(from int) {
	if from < 3 {
		adoptFormat2(s)
	}
	if from < 4 {
		adoptFormat3(s)
	}
	// A version without its own list of hidden personal details, which is every version written
	// before format 4 and before format 4 held one, starts from the full list's.
	for _, r := range s.Resumes {
		if _, ok := r["hidden"]; !ok {
			r["hidden"] = s.Profile["hidden"]
		}
	}
	oneTextPerResume(s)
	headlineIntoTexts(s)
	for _, r := range s.Resumes {
		adoptEntryOrder(s, r)
	}
	// A version without its own list of hidden own fields, which is every version written before
	// they were kept per version, hides the ones the full list hides: that is what it printed.
	for _, r := range s.Resumes {
		if _, ok := r["hidden_own"]; !ok {
			r["hidden_own"] = joinIDs(hiddenOwn(s, ""))
		}
	}
	// A version lists only own fields that exist. An id left in a hand edited file would hide the
	// own field that is given that id later.
	own := map[string]bool{}
	for _, row := range s.Tables["extra_lines"] {
		own[row["id"]] = true
	}
	for _, r := range s.Resumes {
		kept := map[string]bool{}
		for _, id := range strings.Split(r["hidden_own"], ",") {
			if own[id] {
				kept[id] = true
			}
		}
		r["hidden_own"] = joinIDs(kept)
	}
	fix := func(get func() string, set func(string)) {
		if to, ok := retiredTemplates[get()]; ok {
			set(to)
		}
		if _, ok := templates[get()]; !ok {
			set("double")
		}
	}
	fix(func() string { return s.Settings["default_template"] },
		func(v string) { s.Settings["default_template"] = v })
	if !knownAccent(s.Settings["accent"]) {
		s.Settings["accent"] = defaultAccent
	}
	for _, resume := range s.Resumes {
		c := resume
		fix(func() string { return c["template"] }, func(v string) { c["template"] = v })
		if !knownAccent(c["accent"]) {
			c["accent"] = defaultAccent
		}
	}
	for _, m := range append([]map[string]string{s.Settings}, s.Resumes...) {
		m["lang"] = cleanLang(m["lang"])
		m["order"] = strings.Join(cleanOrder(m["order"]), ",")
	}
}

// adoptFormat2 carries a format 2 document (0.2.0) to format 3. Nothing typed is lost: new
// columns arrive blank, and the two things that go are replaced by what took their place.
//
//   - pin_top "licences", on the settings or on a version, becomes an order with the
//     credentials first, which prints them right after the profile as the pin did.
//   - Name sets are dropped, rows and choice both. The CV language replaces them.
//   - A study with an expected end and no end date is current, which is how the page
//     already printed it.
//   - Version names become unique: a second "Stage" becomes "Stage (2)".
func adoptFormat2(s *Store) {
	blank := func(table string, cols ...string) {
		for _, r := range s.Tables[table] {
			for _, c := range cols {
				if _, ok := r[c]; !ok {
					r[c] = ""
				}
			}
		}
	}
	blank("experiences", "body")
	blank("education", "body")
	for _, r := range s.Tables["education"] {
		if _, ok := r["is_current"]; !ok {
			r["is_current"] = boolStr(r["date_end"] == "" && r["expected_end"] != "")
		}
	}
	blank("bullets", "education_id")
	blank("activities", "role", "org", "date_start", "date_end")
	for _, r := range s.Tables["activities"] {
		if _, ok := r["is_current"]; !ok {
			r["is_current"] = "0"
		}
	}

	// normalise has already given the settings the default order, so the pin decides here
	// rather than an order being absent: a format 2 document never held one.
	for _, m := range append([]map[string]string{s.Settings}, s.Resumes...) {
		order := orderKeys
		if m["pin_top"] == "licences" {
			order = moveOrderKey(orderKeys, "licences", true)
		}
		m["order"] = strings.Join(order, ",")
		delete(m, "pin_top")
		delete(m, "name_set")
	}
	for _, r := range s.Resumes {
		if _, ok := r["description"]; !ok {
			r["description"] = ""
		}
	}
	delete(s.Tables, "name_sets")
	delete(s.Seq, "name_sets")

	taken := map[string]bool{}
	for _, r := range s.Resumes {
		name := r["job_title"]
		for n := 2; taken[nameKey(name)]; n++ {
			name = fmt.Sprintf("%s (%d)", strings.TrimSpace(r["job_title"]), n)
		}
		r["job_title"] = name
		taken[nameKey(name)] = true
	}
}

// adoptFormat3 carries a format 3 document (0.3.0) to format 4. What printed before still
// prints, word for word:
//
//   - A street or a postcode printed whenever it was filled in. A personal detail can now be
//     hidden, and these two start hidden, but only where they are empty: one already filled in
//     stays on the resume.
//   - An extra line with a label and a value printed as "Label: value". Only the value prints
//     now, so the label is folded into the value once. The label stays as the field's name.
//     A label without a value printed alone before and prints nothing now: it is a field named
//     and not yet filled in.
func adoptFormat3(s *Store) {
	var hidden []string
	for _, c := range optionalProfileCols {
		if strings.TrimSpace(s.Profile[c]) == "" {
			hidden = append(hidden, c)
		}
	}
	s.Profile["hidden"] = strings.Join(hidden, ",")
	for _, r := range s.Tables["extra_lines"] {
		if r["label"] != "" && r["value"] != "" {
			r["value"] = r["label"] + ": " + r["value"]
		}
	}
}

// profileHidden reports whether a personal detail is left off the resume. The map is the one
// that holds the list: the profile for the full list, the row of a saved version for that version.
func profileHidden(profile map[string]string, field string) bool {
	return slices.Contains(strings.Split(profile["hidden"], ","), field)
}

// hiddenFrom is the map that says which personal details a resume leaves off: the saved
// version's own row, or the profile for the full list.
func hiddenFrom(db *Store, resumeID string) map[string]string {
	if resumeID != "" {
		if resume := db.row("resumes", resumeID); resume != nil {
			return resume
		}
	}
	return db.Profile
}

// setProfileHidden shows or hides one personal detail, keeping the list in the order of the
// form so the stored value does not depend on the order the eyes were pressed in.
func setProfileHidden(profile map[string]string, field string, hide bool) {
	var out []string
	for _, f := range profileFields {
		if f.Name == field && !hide {
			continue
		}
		if f.Name == field || profileHidden(profile, f.Name) {
			out = append(out, f.Name)
		}
	}
	profile["hidden"] = strings.Join(out, ",")
}

// nameKey is what two version names are compared by: case and surrounding space do not make
// a name different.
func nameKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// cleanLang keeps a known language code and turns anything else into the default.
func cleanLang(v string) string {
	for _, l := range cvLanguages {
		if v == l {
			return v
		}
	}
	return cvLanguages[0]
}

// cleanOrder reads a stored order, a comma separated list of orderKeys. Unknown and repeated
// keys are dropped, and a key the list leaves out is added at the end, so every section is
// on the page exactly once whatever the file held.
func cleanOrder(v string) []string {
	seen := map[string]bool{}
	var out []string
	for _, k := range strings.Split(v, ",") {
		k = strings.TrimSpace(k)
		if slices.Contains(orderKeys, k) && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	for _, k := range orderKeys {
		if !seen[k] {
			out = append(out, k)
		}
	}
	return out
}

// moveOrderKey returns order with key moved to the front, or, with first false, back to its
// default place: right after the section that precedes it in orderKeys.
func moveOrderKey(order []string, key string, first bool) []string {
	rest := slices.DeleteFunc(slices.Clone(order), func(k string) bool { return k == key })
	if first {
		return append([]string{key}, rest...)
	}
	at := 0
	if i := slices.Index(orderKeys, key); i > 0 {
		at = slices.Index(rest, orderKeys[i-1]) + 1
	}
	return slices.Insert(rest, at, key)
}

// credentialsFirst is how an order answers the question pin_top used to: are the credentials
// printed before the work experience?
func credentialsFirst(order []string) bool {
	return slices.Index(order, "licences") < slices.Index(order, "experiences")
}

func (s *Store) Dump() []byte {
	// Indented, because this is also the file the user exports and may open. Map keys marshal
	// in sorted order, which is what makes export, import, export byte-identical.
	out, err := json.MarshalIndent(struct {
		About guide `json:"about"`
		*Store
	}{newGuide(), s}, "", " ")
	if err != nil {
		return []byte("{}")
	}
	return append(out, '\n')
}

// ---------- generic row access ----------

// table returns the rows of a pool table, or of cvs, which lives in its own field because the
// saved versions are the product's point rather than one more section.
func (s *Store) table(name string) []map[string]string {
	if name == "resumes" {
		return s.Resumes
	}
	return s.Tables[name]
}

func (s *Store) setTable(name string, rows []map[string]string) {
	if name == "resumes" {
		s.Resumes = rows
		return
	}
	s.Tables[name] = rows
}

func (s *Store) maxID(table string) int {
	n := 0
	for _, r := range s.table(table) {
		if id := atoi(r["id"]); id > n {
			n = id
		}
	}
	return n
}

// ordering is the ways a list can be sorted.
type ordering int

const (
	byPos     ordering = iota // ORDER BY pos, id
	byDate                    // is_current DESC, IFNULL(date_start,'') DESC, id DESC
	byCreated                 // created_at DESC, id DESC
	byStart                   // is_current DESC, IFNULL(date_start,'') DESC, pos, id
)

// orderOf: work experience reads newest first, which is what a reader expects, until you
// drag a row. Dragging sets a flag and from then on your order is the order, because an
// automatic sort that silently undoes a deliberate move is worse than no sort at all.
// Studies and activities sort the same way, except that rows with the same start, which for
// activities is every undated one, keep the order they were put in.
func orderOf(db *Store, table string) ordering {
	if getSetting(db, "manual_order."+table) == "1" {
		return byPos
	}
	return ownOrder(table)
}

// ownOrder is the order of a list nobody dragged a row in.
func ownOrder(table string) ordering {
	switch table {
	case "experiences":
		return byDate
	case "education", "activities":
		return byStart
	}
	return byPos
}

// sortRows copies every row before sorting. A handler may annotate a row (the
// bullets screen writes "_meta"), and on the stored maps that annotation would end up in the
// exported document.
func sortRows(rows []map[string]string, o ordering) []map[string]string {
	out := make([]map[string]string, 0, len(rows))
	for _, r := range rows {
		c := make(map[string]string, len(r))
		for k, v := range r {
			c[k] = v
		}
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch o {
		case byDate:
			if a["is_current"] != b["is_current"] {
				return a["is_current"] > b["is_current"] // 1 before 0
			}
			if a["date_start"] != b["date_start"] {
				return a["date_start"] > b["date_start"]
			}
			return atoi(a["id"]) > atoi(b["id"])
		case byStart:
			if a["is_current"] != b["is_current"] {
				return a["is_current"] > b["is_current"]
			}
			if a["date_start"] != b["date_start"] {
				return a["date_start"] > b["date_start"]
			}
			if a["pos"] != b["pos"] {
				return atoi(a["pos"]) < atoi(b["pos"])
			}
			return atoi(a["id"]) < atoi(b["id"])
		case byCreated:
			if a["created_at"] != b["created_at"] {
				return a["created_at"] > b["created_at"]
			}
			return atoi(a["id"]) > atoi(b["id"])
		default:
			if a["pos"] != b["pos"] {
				return atoi(a["pos"]) < atoi(b["pos"])
			}
			return atoi(a["id"]) < atoi(b["id"])
		}
	})
	return out
}

// rowsOf reads a whole table in a given order, so one HTML template can render any section.
// It is the JSON twin of the SQL function of the same name, and returns the same shape.
func rowsOf(db *Store, table string, o ordering) []map[string]string {
	return sortRows(db.table(table), o)
}

// liveRows is rowsOf restricted to what is on the resume: WHERE archived=0.
func liveRows(db *Store, table string, o ordering) []map[string]string {
	var out []map[string]string
	for _, r := range rowsOf(db, table, o) {
		if r["archived"] != "1" {
			out = append(out, r)
		}
	}
	return out
}

func (s *Store) row(table, id string) map[string]string {
	for _, r := range s.table(table) {
		if r["id"] == id {
			return r
		}
	}
	return nil
}

func (s *Store) count(table string) int { return len(s.table(table)) }

// insert adds a row, assigning the id the way an INTEGER PRIMARY KEY did. The returned id is
// what LastInsertId gave the saved-version handler.
func (s *Store) insert(table string, vals map[string]string) (string, error) {
	if err := s.check(table, vals); err != nil {
		return "", err
	}
	id := s.Seq[table]
	if id < 1 {
		id = 1
	}
	s.Seq[table] = id + 1
	row := map[string]string{"id": strconv.Itoa(id), "pos": "0", "archived": "0",
		"created_at": now(), "updated_at": now()}
	for k, v := range vals {
		row[k] = v
	}
	row["id"] = strconv.Itoa(id)
	s.setTable(table, append(s.table(table), row))
	placeInVersions(s, table, row)
	return row["id"], nil
}

// update writes the named columns of one row and stamps updated_at.
func (s *Store) update(table, id string, vals map[string]string) error {
	row := s.row(table, id)
	if row == nil {
		return fmt.Errorf("no such row %s/%s", table, id)
	}
	if err := s.check(table, vals); err != nil {
		return err
	}
	for k, v := range vals {
		row[k] = v
	}
	row["updated_at"] = now()
	return nil
}

// remove deletes a row and everything that belongs to it: a job or a study takes its bullets,
// a saved version takes its tick list. Leaving either cascade out strands rows nothing can reach.
func (s *Store) remove(table, id string) {
	rows := s.table(table)
	for i, r := range rows {
		if r["id"] == id {
			s.setTable(table, append(rows[:i:i], rows[i+1:]...))
			break
		}
	}
	dropFromVersions(s, table, id)
	switch table {
	case "experiences", "education":
		col := map[string]string{"experiences": "experience_id", "education": "education_id"}[table]
		for _, b := range append([]map[string]string{}, s.Tables["bullets"]...) {
			if b[col] == id {
				s.remove("bullets", b["id"])
				s.dropItems("", "bullets", b["id"])
			}
		}
	case "resumes":
		s.dropItems(id, "", "")
	case "extra_lines":
		for _, r := range s.Resumes {
			if hidden := hiddenOwn(s, r["id"]); hidden[id] {
				delete(hidden, id)
				r["hidden_own"] = joinIDs(hidden)
			}
		}
	}
}

// check is the 16 CHECK constraints, which are nearly free: fifteen are the identical
// length(trim(x)) > 0 and the registry already carries Req per field, because the browser's
// own `required` attribute is written from it. This is the backstop for a value that arrives
// some other way (an import, a pasted document), and it phrases its error exactly as SQLite
// did so fail() and the friendly map below need no change at all.
func (s *Store) check(table string, vals map[string]string) error {
	sec, ok := sectionFor(table)
	if !ok {
		return nil
	}
	for _, f := range sec.Fields {
		v, present := vals[f.Name]
		if f.Req && present && strings.TrimSpace(v) == "" {
			return fmt.Errorf("CHECK constraint failed: length(trim(%s)) > 0", f.Name)
		}
	}
	return nil
}

// ---------- settings ----------

func getSetting(db *Store, key string) string { return db.Settings[key] }

func setSetting(db *Store, key, value string) error {
	db.Settings[key] = value
	return nil
}

// ---------- the tick list of a saved version ----------

// ticked reports the item ids a saved version holds for one kind.
func (s *Store) ticked(resumeID, kind string) map[string]bool {
	out := map[string]bool{}
	for _, it := range s.Items {
		if it["resume_id"] == resumeID && it["kind"] == kind {
			out[it["item_id"]] = true
		}
	}
	return out
}

func (s *Store) hasItem(resumeID, kind, item string) bool {
	return s.ticked(resumeID, kind)[item]
}

func (s *Store) addItem(resumeID, kind, item string) {
	if s.hasItem(resumeID, kind, item) {
		return // INSERT OR IGNORE: the primary key is (cv_id, kind, item_id)
	}
	s.Items = append(s.Items, map[string]string{"resume_id": resumeID, "kind": kind, "item_id": item,
		"pos": "0", "override": ""})
}

// dropItems removes every item matching the fields given; a "" field matches anything, so one
// call narrows by whichever of the three the caller cares about.
func (s *Store) dropItems(resumeID, kind, item string) {
	var keep []map[string]string
	for _, it := range s.Items {
		if (resumeID == "" || it["resume_id"] == resumeID) && (kind == "" || it["kind"] == kind) &&
			(item == "" || it["item_id"] == item) {
			continue
		}
		keep = append(keep, it)
	}
	if keep == nil {
		keep = []map[string]string{}
	}
	s.Items = keep
}

// ---------- helpers ----------

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// now stamps created_at and updated_at. UTC, so timestamps compare across machines.
func now() string { return time.Now().UTC().Format("2006-01-02 15:04:05") }

// ---------- the shape the renderer consumes ----------

type Job struct {
	Role, Org, Place, Dates string
	Start, End              string // raw, for JSON Resume
	Body                    string // the text beside or instead of the bullets
	Bullets                 []string
}

// Activity is one activity. One with a role, an organisation or a date prints like a job;
// one with only a title and a text prints as one line, the way every activity did before.
type Activity struct {
	Title, Role, Org, Body string
	Dates                  string
	Start, End             string // raw; End is "" while it is current
	Current                bool
}

// plain reports whether the activity has nothing but a title and a text.
func (a Activity) plain() bool {
	return a.Role == "" && a.Org == "" && a.Start == "" && a.End == "" && !a.Current
}

type ResumeData struct {
	Name, Headline                  string
	Phone, Email, LinkedIn, Website string
	City, Country                   string
	Street, Postcode                string
	ExtraLines                      []string
	Profile                         string
	Accent                          string
	Photo                           []byte
	Jobs, Schools                   []Job
	Certs, Licences, Langs          []string
	Activities                      []Activity
	ShowPhoto                       bool
	// Lang is the language the CV prints in, one of cvLanguages, and Order the sections below
	// the profile in the order they print, from orderKeys. Load writes every date in Lang.
	Lang  string
	Order []string
	// PinTop lifts the licence and certificate block above work experience for this
	// application. Empty means it sits in its usual place. Load sets it from Order.
	PinTop string
	Skills []string
}

// pick limits a section to the items ticked for a resume. resumeID "" means "everything not
// archived", which is what the whole-pool preview shows. A saved version prints exactly what
// it holds: the editor shows a version's own ticks, so a row unticked in the full list but
// ticked in the version is on its page, as it is on the screen.
func pick(db *Store, kind, resumeID string) func(row map[string]string) bool {
	if resumeID == "" {
		return func(r map[string]string) bool { return r["archived"] != "1" }
	}
	on := db.ticked(resumeID, kind)
	return func(r map[string]string) bool { return on[r["id"]] }
}

// selected is the rows of one section on one resume, through pick: the live rows for the full
// list, the rows a saved version holds for that version.
func selected(db *Store, table, resumeID string) []map[string]string {
	keep := pick(db, table, resumeID)
	var out []map[string]string
	for _, r := range rowsIn(db, resumeID, table) {
		if keep(r) {
			out = append(out, r)
		}
	}
	return out
}

// Load reads one resume's worth of rows: the ticked ones for a saved version, everything not
// archived for resumeID "".
func Load(db *Store, resumeID string) (*ResumeData, error) {
	d := &ResumeData{Accent: getSetting(db, "accent"), ShowPhoto: getSetting(db, "show_photo") != "0",
		Lang: cleanLang(getSetting(db, "lang")), Order: cleanOrder(getSetting(db, "order"))}
	if resumeID != "" {
		// a saved version keeps its own accent, its own answer to "photo?", its own language
		// and its own section order; the live pool preview has no version of its own and
		// shows the global defaults
		if resume := db.row("resumes", resumeID); resume != nil {
			if resume["accent"] != "" {
				d.Accent = resume["accent"]
			}
			d.ShowPhoto = resume["show_photo"] != "0"
			d.Lang, d.Order = cleanLang(resume["lang"]), cleanOrder(resume["order"])
		}
	}
	if credentialsFirst(d.Order) {
		d.PinTop = "licences"
	}
	// A hidden personal detail is read as empty, which is what every template already does
	// with a detail that was never filled in. A saved version hides its own.
	hide := hiddenFrom(db, resumeID)
	p := map[string]string{}
	for k, v := range db.Profile {
		if !profileHidden(hide, k) {
			p[k] = v
		}
	}
	d.Name = p["full_name"]
	d.City, d.Country = p["city"], p["country"]
	d.Street, d.Postcode = p["street"], p["postcode"]
	d.Phone, d.Email = p["phone"], p["email"]
	d.LinkedIn, d.Website = p["linkedin"], p["website"]

	// Extra lines, the own fields, belong to the person, so every resume gets the ones it does
	// not hide. Only the value prints: the label is the field's name in the editor. A field
	// with a name and no value yet prints nothing.
	hiddenLines := hiddenOwn(db, resumeID)
	for _, r := range rowsIn(db, resumeID, "extra_lines") {
		if v := strings.TrimSpace(r["value"]); v != "" && !hiddenLines[r["id"]] {
			d.ExtraLines = append(d.ExtraLines, v)
		}
	}

	d.Photo = db.photoBytes()

	// the profile paragraph and the headline come from the profile text the resume shows; a
	// resume that shows none prints neither
	if rows := selected(db, "descriptions", resumeID); len(rows) > 0 {
		d.Profile, d.Headline = rows[0]["body"], rows[0]["headline"]
	}

	for _, r := range selected(db, "experiences", resumeID) {
		cur := r["is_current"] == "1"
		j := Job{Role: oneLine(r["role"]), Org: oneLine(r["org"]), Place: oneLine(r["place"]),
			Start: r["date_start"], End: r["date_end"], Body: r["body"]}
		j.Dates = dateRange(d.Lang, j.Start, j.End, cur)
		if cur {
			j.End = ""
		}
		for _, b := range selected(db, "bullets", resumeID) {
			if b["experience_id"] == r["id"] && b["education_id"] == "" {
				j.Bullets = append(j.Bullets, b["body"])
			}
		}
		d.Jobs = append(d.Jobs, j)
	}

	for _, r := range selected(db, "education", resumeID) {
		// A study written before format 3 with an expected end and no end date was current,
		// and still is when the box was never ticked.
		expected, note := r["expected_end"], r["note"]
		cur := r["is_current"] == "1" || (r["date_end"] == "" && expected != "")
		j := Job{Role: oneLine(r["program"]), Org: oneLine(r["institution"]), Place: oneLine(r["place"]),
			Start: r["date_start"], End: r["date_end"], Body: r["body"]}
		j.Dates = dateRange(d.Lang, j.Start, j.End, cur)
		if cur {
			j.End = ""
		}
		for _, b := range selected(db, "bullets", resumeID) {
			if b["education_id"] == r["id"] {
				j.Bullets = append(j.Bullets, b["body"])
			}
		}
		if note == "" && expected != "" {
			note = word(d.Lang, "expected") + " " + fmtDate(d.Lang, expected)
		}
		if j.Place != "" {
			j.Org += ", " + j.Place
			j.Place = ""
		}
		if note != "" {
			j.Org += " · " + note
		}
		d.Schools = append(d.Schools, j)
	}

	for _, r := range selected(db, "certificates", resumeID) {
		s := r["name"]
		if r["year"] != "" {
			s += " (" + r["year"] + ")"
		}
		d.Certs = append(d.Certs, s)
	}
	// Composed here rather than in the query like the other short lists, because the expiry is
	// a stored 'YYYY-MM' and every other date on the page goes through fmtDate. Concatenating
	// it raw printed "2030-06" next to "Jun 2030" elsewhere.
	for _, r := range selected(db, "licences", resumeID) {
		name := r["name"]
		if r["issuer"] != "" {
			name += ", " + r["issuer"]
		}
		if r["expires"] != "" {
			name += " (" + word(d.Lang, "until") + " " + fmtDate(d.Lang, r["expires"]) + ")"
		}
		d.Licences = append(d.Licences, name)
	}
	for _, r := range selected(db, "languages", resumeID) {
		s := r["name"]
		if r["level"] != "" {
			s += " (" + r["level"] + ")"
		}
		d.Langs = append(d.Langs, s)
	}
	for _, r := range selected(db, "activities", resumeID) {
		a := Activity{Title: oneLine(r["title"]), Role: oneLine(r["role"]), Org: oneLine(r["org"]), Body: r["body"],
			Start: r["date_start"], End: r["date_end"], Current: r["is_current"] == "1"}
		a.Dates = dateRange(d.Lang, a.Start, a.End, a.Current)
		if a.Current {
			a.End = ""
		}
		d.Activities = append(d.Activities, a)
	}
	for _, r := range selected(db, "skills", resumeID) {
		d.Skills = append(d.Skills, r["name"])
	}
	return d, nil
}

// activityLine is an activity as the page prints it on one line: the title, then its text.
func activityLine(title, body string) string {
	if body != "" {
		return title + ": " + body
	}
	return title
}

// renderResume loads the rows and draws them. resumeID "" means everything not archived.
func renderResume(db *Store, resumeID string) (*fpdf.Fpdf, *ResumeData, error) {
	tmpl := getSetting(db, "default_template")
	if resumeID != "" {
		resume := db.row("resumes", resumeID)
		if resume == nil {
			return nil, nil, fmt.Errorf("resume %s: no such saved version", resumeID)
		}
		tmpl = resume["template"]
	}
	data, err := Load(db, resumeID)
	if err != nil {
		return nil, nil, err
	}
	pdf, err := Render(data, tmpl)
	return pdf, data, err
}

// ---------- photo ----------

func (s *Store) photoBytes() []byte {
	b, err := base64.StdEncoding.DecodeString(s.Photo)
	if err != nil {
		return nil
	}
	return b
}

// Crop is what the picker in the browser produces: how far in you zoomed, and where you
// dragged. offx and offy are 0..1 across whatever room the zoom leaves, so 0.5 is centred.
// The same numbers drive the on-screen preview and the crop here, which is what makes the
// preview honest.
type Crop struct{ OffX, OffY, Zoom float64 }

// preparePhoto turns any uploaded JPEG / PNG / GIF into what the template wants: a square
// cut at the requested zoom and position, scaled to sizePx. JPEG q85 at 600px is ~60KB,
// against ~400KB as PNG.
func preparePhoto(src []byte, c Crop, sizePx int) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, errPhotoRead
	}
	c.Zoom = max(1, min(8, c.Zoom))
	c.OffX, c.OffY = max(0, min(1, c.OffX)), max(0, min(1, c.OffY))
	b := img.Bounds()
	side := max(1, int(float64(min(b.Dx(), b.Dy()))/c.Zoom))
	sq := image.Rect(0, 0, side, side).Add(image.Pt(
		b.Min.X+int(float64(b.Dx()-side)*c.OffX),
		b.Min.Y+int(float64(b.Dy()-side)*c.OffY),
	))
	dst := image.NewRGBA(image.Rect(0, 0, sizePx, sizePx))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, sq, xdraw.Src, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// placeholderPhoto keeps the layout intact while the app is still empty. Drawn in code
// rather than shipped as an asset, so there is no file to embed.
func placeholderPhoto() []byte {
	const px = 300
	img := image.NewRGBA(image.Rect(0, 0, px, px))
	bg, fg := color.RGBA{206, 212, 220, 255}, color.RGBA{150, 156, 164, 255}
	for y := range px {
		for x := range px {
			c := bg
			dx, dy := float64(x-px/2), float64(y)-px*0.36
			if dx*dx/(px*px*0.017)+dy*dy/(px*px*0.026) < 1 { // head
				c = fg
			}
			if dy > px*0.12 && dx*dx/(px*px*0.075)+(dy-px*0.62)*(dy-px*0.62)/(px*px*0.14) < 1 {
				c = fg // shoulders
			}
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	jpeg.Encode(&b, img, &jpeg.Options{Quality: 85})
	return b.Bytes()
}
