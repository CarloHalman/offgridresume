package resume

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/jpeg"
	"net/url"
	"strings"
	"testing"

	"offgridresume/internal/web"
)

func jpegSize(t *testing.T, b []byte) (int, int) {
	t.Helper()
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Width, cfg.Height
}

// ask runs one request through the router the way the browser bridge does.
func ask(db *Store, method, url, body string) *web.Response {
	r := web.NewRequest(method, url, body)
	r.Header.Set("X-Requested-With", "test")
	w := web.NewResponse()
	Routes(db).ServeHTTP(w, r)
	return w
}

// One case per route. The routes are the contract the templates are written against: every
// action in the editor is a <form action="/entries/skills">, so a route that changes shape
// breaks a form somewhere in app.gohtml rather than failing a compile.
func TestEveryRouteAnswers(t *testing.T) {
	cases := []struct {
		name, method, url, body string
		want                    int
		contains                string
	}{
		{"editor", "GET", "/", "", 200, "<title>OffGridResume</title>"},
		{"editor, one section", "GET", "/?tab=skills", "", 200, `data-table="skills"`},
		{"editor, paired section", "GET", "/?tab=licences", "", 200, `data-table="certificates"`},
		{"live preview", "GET", "/pdf", "", 200, "%PDF"},
		{"portrait", "GET", "/photo", "", 200, "\xff\xd8\xff"},
		{"add a row", "POST", "/entries/skills", "name=Welding", 204, ""},
		{"edit a row", "POST", "/entries/skills", "id=1&name=Renamed", 204, ""},
		{"blank required field", "POST", "/entries/skills", "name=", 400, "This needs a name"},
		{"unknown section", "POST", "/entries/nope", "name=x", 404, "unknown section"},
		{"tick a row", "POST", "/entries/skills/1/visible", "on=1", 204, ""},
		{"untick a row", "POST", "/entries/skills/1/visible", "", 204, ""},
		{"tick-all, one section", "POST", "/entries/skills/visible-all", "on=1", 204, ""},
		{"untick-all, one section", "POST", "/entries/skills/visible-all", "", 204, ""},
		{"tick-all, unknown section", "POST", "/entries/nope/visible-all", "on=1", 404, "unknown section"},
		{"tick-all, the whole pool", "POST", "/entries/visible-all", "on=1", 204, ""},
		{"untick-all, the whole pool", "POST", "/entries/visible-all", "", 204, ""},
		{"reorder", "POST", "/entries/skills/reorder", "ids=3,2,1", 204, ""},
		{"delete a row", "POST", "/entries/skills/2/delete", "", 204, ""},
		{"profile, old URL", "GET", "/profile", "", 301, ""},
		{"save the profile", "POST", "/profile", "full_name=Anna+Vos", 303, ""},
		{"the template", "POST", "/template", "key=single", 204, ""},
		{"an unknown template", "POST", "/template", "key=nope", 404, "unknown template"},
		{"the accent", "POST", "/look", "accent=115e59", 204, ""},
		{"the photo toggle", "POST", "/photo", "on=1", 204, ""},
		{"the section order", "POST", "/order", "order=licences,experiences", 204, ""},
		{"the theme", "POST", "/theme", "", 204, ""},
		{"settings, old URL", "GET", "/settings", "", 303, ""},
		{"help, old URL", "GET", "/help", "", 303, ""},
		{"the out folder", "POST", "/settings", "out_dir=/tmp", 204, ""},
		{"saved, old URL", "GET", "/saved", "", 303, ""},
		{"save a version", "POST", "/saved", "name=Controller&company=Acme", 303, ""},
		{"save a version under a name in use", "POST", "/saved", "name=team+leader+plants", 400, "already a version with this name"},
		{"open a version", "GET", "/saved/1", "", 200, `aria-current="true"`},
		{"a version that is gone", "GET", "/saved/9999", "", 404, ""},
		{"a version's PDF", "GET", "/saved/1/pdf", "", 200, "%PDF"},
		{"tick, on a version", "POST", "/saved/1/toggle/skills/3", "", 303, ""},
		{"tick an unknown kind", "POST", "/saved/1/toggle/nope/3", "", 404, "unknown section"},
		{"the editor, a version open", "GET", "/?resume=1&tab=skills", "", 200, `aria-current="true"`},
		{"tick, with a version open", "POST", "/entries/skills/3/visible", "resume=1&on=1", 204, ""},
		{"tick, in a version that is gone", "POST", "/entries/skills/3/visible", "resume=9999&on=1", 404, ""},
		{"the pool state of a version", "GET", "/pool-state?resume=1", "", 200, ""},
		{"load a version that is gone", "POST", "/saved/9999/load", "", 404, ""},
		{"export a version", "POST", "/saved/1/export", "filename=resume-anna", 200, `"pages"`},
		{"generate a version", "POST", "/saved/1/generate", "", 200, `"pages"`},
		{"delete a version", "POST", "/saved/2/delete", "", 303, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db := demo(t) // a fresh document per case, so no case can depend on another
			w := ask(db, c.method, c.url, c.body)
			if w.Code != c.want {
				t.Errorf("%s %s = %d, want %d (%s)", c.method, c.url, w.Code, c.want,
					strings.TrimSpace(w.Text()))
			}
			if c.contains != "" && !strings.Contains(w.Text(), c.contains) {
				t.Errorf("%s %s: answer does not contain %q", c.method, c.url, c.contains)
			}
		})
	}
}

// Every write has to leave the pane re-renderable, because that is what app.js does next.
func TestAWriteLeavesThePaneRenderable(t *testing.T) {
	db := demo(t)
	if w := ask(db, "POST", "/entries/skills", "name=Welding"); w.Code != 204 {
		t.Fatalf("add: %d %s", w.Code, w.Text())
	}
	w := ask(db, "GET", "/?tab=skills", "")
	if w.Code != 200 || !strings.Contains(w.Text(), "Welding") {
		t.Fatalf("the new row is not on the re-rendered pane (%d)", w.Code)
	}
}

// The tick is `archived` read the useful way round, and it has to reach the PDF.
func TestUntickingARowRemovesItFromTheCV(t *testing.T) {
	db := demo(t)
	before, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	// the fixture has skills that are already unticked, so pick one that is actually on the resume
	live := liveRows(db, "skills", byPos)
	if len(live) == 0 {
		t.Fatal("the fixture should have at least one ticked skill")
	}
	id, name := live[0]["id"], live[0]["name"]
	if w := ask(db, "POST", "/entries/skills/"+id+"/visible", ""); w.Code != 204 {
		t.Fatalf("untick: %d", w.Code)
	}
	after, err := Load(db, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Skills) != len(before.Skills)-1 {
		t.Fatalf("skills went from %d to %d, want one fewer", len(before.Skills), len(after.Skills))
	}
	for _, s := range after.Skills {
		if s == name {
			t.Fatalf("%q is unticked and still on the resume", name)
		}
	}
}

// Tick-all on one section is the per-row tick taken to every row of that table, and it must
// leave every other table exactly as it was.
func TestTickAllOnOneSection(t *testing.T) {
	db := demo(t)
	if w := ask(db, "POST", "/entries/skills/visible-all", "on=1"); w.Code != 204 {
		t.Fatalf("tick all: %d %s", w.Code, w.Text())
	}
	for _, r := range db.table("skills") {
		if r["archived"] == "1" {
			t.Fatalf("skill %s is still archived after tick-all", r["id"])
		}
	}
	langBefore := map[string]string{}
	for _, r := range db.table("languages") {
		langBefore[r["id"]] = r["archived"]
	}
	if w := ask(db, "POST", "/entries/skills/visible-all", ""); w.Code != 204 {
		t.Fatalf("untick all: %d %s", w.Code, w.Text())
	}
	for _, r := range db.table("skills") {
		if r["archived"] != "1" {
			t.Fatalf("skill %s is still ticked after untick-all", r["id"])
		}
	}
	for _, r := range db.table("languages") {
		if r["archived"] != langBefore[r["id"]] {
			t.Fatalf("ticking skills touched languages too")
		}
	}
}

// The rail-wide control walks every registry section's table in one write.
func TestTickAllPoolWide(t *testing.T) {
	db := demo(t)
	if w := ask(db, "POST", "/entries/visible-all", "on=1"); w.Code != 204 {
		t.Fatalf("tick all: %d %s", w.Code, w.Text())
	}
	for _, s := range sections {
		for i, r := range byPosRows(db, s.Table) {
			// a resume shows one profile text, so ticking them all shows the first
			if (r["archived"] == "1") != (s.Table == "descriptions" && i > 0) {
				t.Fatalf("%s row %s is archived = %q after the pool-wide tick-all", s.Table, r["id"], r["archived"])
			}
		}
	}
	if w := ask(db, "POST", "/entries/visible-all", ""); w.Code != 204 {
		t.Fatalf("untick all: %d %s", w.Code, w.Text())
	}
	for _, s := range sections {
		for _, r := range db.table(s.Table) {
			if r["archived"] != "1" {
				t.Fatalf("%s row %s is still ticked after the pool-wide untick-all", s.Table, r["id"])
			}
		}
	}
}

func byPosRows(db *Store, table string) []map[string]string { return rowsOf(db, table, byPos) }

// tickState is what a tick-all control reads to choose its face: fully ticked, fully unticked,
// mixed, or nothing there to tick at all.
func TestTickState(t *testing.T) {
	cases := []struct {
		name string
		rows []map[string]string
		want string
	}{
		{"empty", nil, "empty"},
		{"all ticked", []map[string]string{{"archived": "0"}, {"archived": ""}}, "all"},
		{"all unticked", []map[string]string{{"archived": "1"}, {"archived": "1"}}, "none"},
		{"mixed", []map[string]string{{"archived": "1"}, {"archived": "0"}}, "mixed"},
	}
	for _, c := range cases {
		if got := tickState(c.rows); got != c.want {
			t.Errorf("%s: tickState = %q, want %q", c.name, got, c.want)
		}
	}
}

// Saving a version snapshots the bullets too. They are not in `sections`, and leaving them out
// made every saved resume render its jobs as bare title lines.
func TestSavingAVersionKeepsTheBullets(t *testing.T) {
	db := demo(t)
	if w := ask(db, "POST", "/saved", "name=Controller"); w.Code != 303 {
		t.Fatalf("save: %d %s", w.Code, w.Text())
	}
	id := db.Resumes[len(db.Resumes)-1]["id"]
	if len(db.ticked(id, "bullets")) == 0 {
		t.Fatal("the snapshot has no bullets in it")
	}
	d, err := Load(db, id)
	if err != nil {
		t.Fatal(err)
	}
	bullets := 0
	for _, j := range d.Jobs {
		bullets += len(j.Bullets)
	}
	if bullets == 0 {
		t.Fatal("the saved version renders its jobs as bare title lines")
	}
}

// A saved version remembers its own template, accent, photo answer and section order, credentials
// first included, so the same pool renders differently per application. setLook is the one place
// that writes them.
func TestASavedVersionKeepsItsOwnLook(t *testing.T) {
	db := demo(t)
	id := db.Resumes[0]["id"]
	ask(db, "POST", "/template", "resume="+id+"&key=ats")
	ask(db, "POST", "/look", "resume="+id+"&accent=115e59")
	ask(db, "POST", "/photo", "resume="+id+"&on=0")
	ask(db, "POST", "/order", "resume="+id+"&order=licences,experiences,education,skills,activities")
	resume := db.row("resumes", id)
	if resume["template"] != "ats" || resume["accent"] != "115e59" || resume["show_photo"] != "0" || !strings.HasPrefix(resume["order"], "licences,") {
		t.Fatalf("the version did not keep its own look: %v", resume)
	}
	if getSetting(db, "default_template") == "ats" || credentialsFirst(cleanOrder(getSetting(db, "order"))) {
		t.Fatal("a version's choice leaked into the global default")
	}
	d, err := Load(db, id)
	if err != nil {
		t.Fatal(err)
	}
	if d.Accent != "115e59" || d.ShowPhoto || d.PinTop != "licences" {
		t.Fatalf("the renderer was handed the wrong look: %+v", d)
	}
}

// Loading a version back ticks exactly what it holds and unticks the rest. An id that matches
// nothing must not archive the entire pool, which is what it did before the guard.
func TestLoadingAMissingVersionChangesNothing(t *testing.T) {
	db := demo(t)
	before := len(mustLoad(t, db, "").Skills)
	if w := ask(db, "POST", "/saved/9999/load", ""); w.Code != 404 {
		t.Fatalf("want 404, got %d", w.Code)
	}
	if after := len(mustLoad(t, db, "").Skills); after != before {
		t.Fatalf("skills went from %d to %d on a load that should have done nothing", before, after)
	}
}

// The photo arrives base64 in an ordinary form field rather than as a multipart upload, and
// comes out of the store as a 600px square JPEG.
func TestPhotoUploadCropsAndStores(t *testing.T) {
	db := demo(t)
	body := "photo=" + base64.StdEncoding.EncodeToString(placeholderPhoto()) +
		"&zoom=1&offx=0.5&offy=0.28"
	w := ask(db, "POST", "/profile/photo", strings.ReplaceAll(body, "+", "%2B"))
	if w.Code != 303 {
		t.Fatalf("upload: %d %s", w.Code, w.Text())
	}
	stored := db.photoBytes()
	if x, y := jpegSize(t, stored); x != 600 || y != 600 {
		t.Fatalf("stored photo is %dx%d, want 600x600", x, y)
	}
	// and the route that serves it hands back exactly those bytes
	got := ask(db, "GET", "/photo", "")
	if !bytes.Equal(got.Body.Bytes(), stored) {
		t.Error("GET /photo did not return the stored portrait")
	}
	if _, _, err := image.Decode(bytes.NewReader(got.Body.Bytes())); err != nil {
		t.Errorf("what /photo serves is not a decodable image: %v", err)
	}
}

func TestPhotoUploadRejectsRubbish(t *testing.T) {
	db := demo(t)
	if w := ask(db, "POST", "/profile/photo", "photo=notbase64!!"); w.Code != 400 {
		t.Fatalf("want 400, got %d", w.Code)
	}
}

// A picture that was uploaded can be taken away again. It leaves the document, so the export
// does not carry it, and no template has an image to draw, whatever the photo switch says.
func TestPhotoCanBeRemoved(t *testing.T) {
	db := demo(t)
	if len(db.Photo) == 0 {
		t.Fatal("the example has a picture, so there is something to remove")
	}
	if page := ask(db, "GET", "/?tab=profile", "").Text(); !strings.Contains(page, "Remove picture") {
		t.Fatal("with a picture the page offers to remove it")
	}
	if pdf := ask(db, "GET", "/pdf", ""); !bytes.Contains(pdf.Body.Bytes(), []byte("/Subtype /Image")) {
		t.Fatal("with a picture the preview carries it, or this test proves nothing")
	}
	if w := ask(db, "POST", "/profile/photo/remove", ""); w.Code != 204 {
		t.Fatalf("remove: %d %s", w.Code, w.Text())
	}
	if len(db.Photo) != 0 || len(db.photoBytes()) != 0 {
		t.Fatal("the picture is still in the document")
	}
	if page := ask(db, "GET", "/?tab=profile", "").Text(); strings.Contains(page, "Remove picture") {
		t.Error("with no picture there is nothing to remove, and the page must not say so")
	}
	var out struct{ Photo *string }
	if err := json.Unmarshal(db.Dump(), &out); err != nil || out.Photo == nil || *out.Photo != "" {
		t.Fatalf("the export must carry an empty picture, got %v, %v", out.Photo, err)
	}
	for _, tmpl := range TemplateList() {
		d, err := Load(db, "")
		if err != nil {
			t.Fatal(err)
		}
		pdf, err := Render(d, tmpl.Key)
		if err != nil {
			t.Fatal(err)
		}
		var raw bytes.Buffer
		if err := pdf.Output(&raw); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw.Bytes(), []byte("/Subtype /Image")) {
			t.Errorf("template %s still embeds an image with no picture", tmpl.Key)
		}
	}
	// and a picture can be put back
	up := "photo=" + strings.ReplaceAll(base64.StdEncoding.EncodeToString(placeholderPhoto()), "+", "%2B")
	if w := ask(db, "POST", "/profile/photo", up); w.Code != 303 || len(db.photoBytes()) == 0 {
		t.Fatalf("a new picture after removal: %d", w.Code)
	}
}

// Export and generate answer with the file itself, because there is no folder to write to.
func TestExportAnswersWithTheFile(t *testing.T) {
	db := demo(t)
	w := ask(db, "POST", "/saved/1/export", "filename=resume-export")
	if w.Code != 200 {
		t.Fatalf("export: %d %s", w.Code, w.Text())
	}
	var out struct {
		Path  string `json:"path"`
		Pages int    `json:"pages"`
		PDF   string `json:"pdf"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Path != "resume-export.pdf" || out.Pages < 1 {
		t.Fatalf("got %+v", struct {
			P string
			N int
		}{out.Path, out.Pages})
	}
	raw, err := base64.StdEncoding.DecodeString(out.PDF)
	if err != nil || !bytes.HasPrefix(raw, []byte("%PDF")) {
		t.Fatal("the answer does not carry a PDF")
	}
}

// A name with nothing usable in it still has to produce a file name.
func TestExportNamesAFileWithoutOne(t *testing.T) {
	db := demo(t)
	w := ask(db, "POST", "/saved/1/generate", "")
	var out struct{ Path string }
	json.Unmarshal(w.Body.Bytes(), &out)
	if !strings.HasSuffix(out.Path, ".pdf") || out.Path == ".pdf" {
		t.Fatalf("path = %q", out.Path)
	}
}

// The router is Go 1.22's ServeMux pattern syntax reduced to what these routes use, so the
// precedence it has to get right is the one the route table actually depends on.
func TestRoutePrecedence(t *testing.T) {
	m := web.NewMux()
	hit := ""
	for _, p := range []string{"POST /entries/{table}", "POST /entries/{table}/reorder",
		"POST /entries/{table}/{id}/delete", "GET /saved/{id}", "GET /saved/{id}/pdf",
		"POST /saved/{id}/toggle/{kind}/{item}", "GET /{$}", "GET /pdf"} {
		pat := p
		m.HandleFunc(pat, func(w *web.Response, r *web.Request) { hit = pat })
	}
	for _, c := range []struct{ method, url, want string }{
		{"POST", "/entries/skills", "POST /entries/{table}"},
		{"POST", "/entries/skills/reorder", "POST /entries/{table}/reorder"},
		{"POST", "/entries/skills/7/delete", "POST /entries/{table}/{id}/delete"},
		{"GET", "/saved/3", "GET /saved/{id}"},
		{"GET", "/saved/3/pdf", "GET /saved/{id}/pdf"},
		{"POST", "/saved/3/toggle/skills/9", "POST /saved/{id}/toggle/{kind}/{item}"},
		{"GET", "/", "GET /{$}"},
		{"GET", "/pdf", "GET /pdf"},
	} {
		hit = ""
		m.ServeHTTP(web.NewResponse(), web.NewRequest(c.method, c.url, ""))
		if hit != c.want {
			t.Errorf("%s %s hit %q, want %q", c.method, c.url, hit, c.want)
		}
	}
	// a wildcard must not swallow a path of a different shape
	w := web.NewResponse()
	m.ServeHTTP(w, web.NewRequest("GET", "/nothing/here/at/all", ""))
	if w.Code != web.StatusNotFound {
		t.Errorf("unmatched path = %d, want 404", w.Code)
	}
}

// The shim's own contract: what the 25 handler bodies actually call.
func TestRequestReadsFormAndQuery(t *testing.T) {
	r := web.NewRequest("POST", "/entries/skills?back=/?tab=skills", "name=Welding&id=7")
	if r.FormValue("name") != "Welding" || r.FormValue("id") != "7" {
		t.Error("body values did not parse")
	}
	if r.FormValue("back") != "/?tab=skills" {
		t.Errorf("query values did not merge: %q", r.FormValue("back"))
	}
	if r.URL.Path != "/entries/skills" {
		t.Errorf("path = %q", r.URL.Path)
	}
}

func mustLoad(t *testing.T, db *Store, id string) *ResumeData {
	t.Helper()
	d, err := Load(db, id)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Bullet points hang off a job rather than standing as a section, which is exactly why they
// were missed: the pool-wide control walked the registry, and bullets are not in it. Every
// table a tick can reach has to move, or "tick everything" leaves a resume with its jobs back
// and nothing written under them.
func TestTickAllPoolWideTakesBullets(t *testing.T) {
	db := demo(t)
	if len(db.table("bullets")) == 0 {
		t.Fatal("the fixture has no bullet points, so this proves nothing")
	}
	if w := ask(db, "POST", "/entries/visible-all", ""); w.Code != 204 {
		t.Fatalf("untick all: %d %s", w.Code, w.Text())
	}
	for _, r := range db.table("bullets") {
		if r["archived"] != "1" {
			t.Fatalf("bullet %s survived the pool-wide untick-all", r["id"])
		}
	}
	if w := ask(db, "POST", "/entries/visible-all", "on=1"); w.Code != 204 {
		t.Fatalf("tick all: %d %s", w.Code, w.Text())
	}
	for _, r := range db.table("bullets") {
		if r["archived"] == "1" {
			t.Fatalf("bullet %s stayed off after the pool-wide tick-all", r["id"])
		}
	}
}

// The work experience heading's control owns the bullets under its jobs. A job ticked back on
// with all of its lines still off is not what the button offered.
func TestTickAllExperiencesTakesTheirBullets(t *testing.T) {
	db := demo(t)
	if w := ask(db, "POST", "/entries/experiences/visible-all", ""); w.Code != 204 {
		t.Fatalf("untick all: %d %s", w.Code, w.Text())
	}
	for _, r := range db.table("bullets") {
		if r["archived"] != "1" && r["experience_id"] != "" {
			t.Fatalf("bullet %s survived unticking every job", r["id"])
		}
	}
	if w := ask(db, "POST", "/entries/experiences/visible-all", "on=1"); w.Code != 204 {
		t.Fatalf("tick all: %d %s", w.Code, w.Text())
	}
	for _, r := range db.table("bullets") {
		if r["archived"] == "1" {
			t.Fatalf("bullet %s stayed off after ticking every job", r["id"])
		}
	}
	// and it stops there: no other section moves
	for _, r := range db.table("skills") {
		if r["archived"] == "1" {
			t.Fatal("ticking work experience unticked a skill")
		}
	}
}

// One fold-out's control writes only its own job's lines, which is what `owner` is for.
func TestTickAllBulletsOfOneJob(t *testing.T) {
	db := demo(t)
	jobs := db.table("experiences")
	if len(jobs) < 2 {
		t.Fatal("need two jobs to prove one is left alone")
	}
	mine, theirs := jobs[0]["id"], jobs[1]["id"]
	if len(bulletsOf(db.table("bullets"), mine)) == 0 || len(bulletsOf(db.table("bullets"), theirs)) == 0 {
		t.Fatal("both jobs need bullet points for this to prove anything")
	}
	if w := ask(db, "POST", "/entries/bullets/visible-all", "owner="+mine); w.Code != 204 {
		t.Fatalf("untick one job's bullets: %d %s", w.Code, w.Text())
	}
	for _, b := range bulletsOf(db.table("bullets"), mine) {
		if b["archived"] != "1" {
			t.Fatalf("bullet %s of the named job is still ticked", b["id"])
		}
	}
	for _, b := range bulletsOf(db.table("bullets"), theirs) {
		if b["archived"] == "1" {
			t.Fatalf("bullet %s belongs to another job and should not have moved", b["id"])
		}
	}
}

// The face a control shows has to count the rows the control writes to, or work experience
// reports "everything is on" over a page whose bullets are all missing.
func TestExperienceTickStateCountsBullets(t *testing.T) {
	db := demo(t)
	if w := ask(db, "POST", "/entries/visible-all", "on=1"); w.Code != 204 {
		t.Fatalf("tick all: %d %s", w.Code, w.Text())
	}
	jobs, bullets := db.table("experiences"), db.table("bullets")
	if got := tickAllState("experiences", jobs, bullets); got != "all" {
		t.Fatalf("everything ticked, want all, got %q", got)
	}
	db.update("bullets", bullets[0]["id"], map[string]string{"archived": "1"})
	if got := tickAllState("experiences", db.table("experiences"), db.table("bullets")); got != "mixed" {
		t.Fatalf("one bullet off, want mixed, got %q", got)
	}
	if got := tickAllState("skills", db.table("skills"), db.table("bullets")); got != "all" {
		t.Fatalf("a bullet must not change what the skills control shows, got %q", got)
	}
}

// A growing field is a textarea, so the browser will happily post a newline in it: the key is
// refused in app.js, but a paste never presses a key. The value belongs on one line of the
// resume, so the store gets one line whatever arrives.
func TestGrowFieldsArriveOnOneLine(t *testing.T) {
	db := demo(t)
	body := "name=" + url.QueryEscape("Crisis response\r\nunder extreme\ntime pressure")
	if w := ask(db, "POST", "/entries/skills", body); w.Code >= 400 {
		t.Fatalf("add a skill: %d %s", w.Code, w.Text())
	}
	rows := db.table("skills")
	got := rows[len(rows)-1]["name"]
	if want := "Crisis response under extreme time pressure"; got != want {
		t.Fatalf("stored %q, want %q", got, want)
	}
	// a body keeps its line breaks: they are content there, not an accident
	b := "body=" + url.QueryEscape("First line\nSecond line") + "&experience_id=1"
	if w := ask(db, "POST", "/entries/bullets", b); w.Code >= 400 {
		t.Fatalf("add a bullet: %d %s", w.Code, w.Text())
	}
	bullets := db.table("bullets")
	if got := bullets[len(bullets)-1]["body"]; !strings.Contains(got, "\n") {
		t.Fatalf("a bullet point lost its line break: %q", got)
	}
}

// An own field (an extra line) is a pair where either half may be missing, and only the value
// prints: the name is what the editor calls the field. A field named and not filled in yet
// prints nothing.
func TestExtraLineNeedsOnlyOneHalf(t *testing.T) {
	db := demo(t)
	for _, tc := range []struct{ name, body, want string }{
		{"value alone", "value=" + url.QueryEscape("linkedin.com/in/someone"), "linkedin.com/in/someone"},
		{"label alone", "label=" + url.QueryEscape("Driving licence"), ""},
		{"both", "label=Nationality&value=Dutch", "Dutch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if w := ask(db, "POST", "/entries/extra_lines", tc.body); w.Code >= 400 {
				t.Fatalf("add: %d %s", w.Code, w.Text())
			}
			data, err := Load(db, "")
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, line := range data.ExtraLines {
				if line == tc.want {
					found = true
				}
				if strings.Contains(line, "Driving licence") || strings.Contains(line, "Nationality") {
					t.Fatalf("a field name printed: %q", data.ExtraLines)
				}
			}
			if !found && tc.want != "" {
				t.Fatalf("want %q on the resume, got %q", tc.want, data.ExtraLines)
			}
		})
	}
	// but a row with neither half says nothing and is refused
	if w := ask(db, "POST", "/entries/extra_lines", "label=&value="); w.Code < 400 {
		t.Fatalf("an empty extra line should be refused, got %d", w.Code)
	}
}

// Emptying both boxes of an own field that is stored must reach the store at once: the page
// shows an empty field, and the store used to keep the old name and value until a reload.
func TestEmptyingAStoredOwnFieldIsStored(t *testing.T) {
	db := NewStore()
	mustAsk(t, db, "POST", "/entries/extra_lines", form("label", "Licence", "value", "B"), 204)
	id := db.table("extra_lines")[0]["id"]
	mustAsk(t, db, "POST", "/entries/extra_lines", form("id", id, "label", "", "value", ""), 204)
	row := db.row("extra_lines", id)
	if row["label"] != "" || row["value"] != "" {
		t.Fatalf("the cleared field is stored as %v", row)
	}
	if lines := mustLoad(t, db, "").ExtraLines; len(lines) != 0 {
		t.Fatalf("an emptied field printed %q", lines)
	}
}
