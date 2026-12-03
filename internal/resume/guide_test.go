package resume

import (
	"encoding/json"
	"strings"
	"testing"
)

// The guide comes first in the file and names every field the editor offers, in an empty
// document too, because that is where an AI has nothing else to go by.
func TestADocumentExplainsItself(t *testing.T) {
	out := string(NewStore().Dump())
	if !strings.HasPrefix(out, "{\n \"about\": {") {
		t.Errorf("the guide is not first: %.60q", out)
	}
	var doc struct{ About guide }
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.About.Source != sourceURL {
		t.Errorf("source is %q", doc.About.Source)
	}
	for _, table := range poolTables {
		s, ok := sectionFor(table)
		if !ok {
			t.Fatalf("no section for %s", table)
		}
		for _, f := range s.Fields {
			if strings.HasPrefix(f.Kind, "old") {
				continue
			}
			if !strings.Contains(doc.About.Fields[table], f.Name+" = "+f.Label) {
				t.Errorf("the guide to %s does not name %s: %q", table, f.Name, doc.About.Fields[table])
			}
		}
	}
}

// The guide to a saved version names real columns, and offers what the program knows.
func TestTheGuideToAVersionIsRight(t *testing.T) {
	db := demo(t)
	fields := newGuide().Fields
	for table, row := range map[string]map[string]string{"resumes": db.Resumes[0], "resume_items": db.Items[0]} {
		for _, part := range strings.Split(fields[table], ", ") {
			name, _, ok := strings.Cut(part, " = ")
			if _, have := row[name]; ok && !have {
				t.Errorf("the guide to %s names %q, which no row holds", table, name)
			}
		}
	}
	for _, want := range append([]string{"double or single or ats", defaultAccent}, cvLanguages...) {
		if !strings.Contains(fields["resumes"], want) {
			t.Errorf("the guide to a version leaves out %q", want)
		}
	}
}

// A file filled in by the rules of the guide imports, and prints what was put in it.
func TestADocumentFilledInByTheGuideImports(t *testing.T) {
	var doc map[string]any
	if err := json.Unmarshal(NewStore().Dump(), &doc); err != nil {
		t.Fatal(err)
	}
	doc["profile"].(map[string]any)["full_name"] = "Sam Voorbeeld"
	doc["about"] = map[string]any{"what": "changed by an AI"}
	tables := doc["tables"].(map[string]any)
	tables["experiences"] = []any{map[string]any{"id": "1", "role": "Baker", "org": "Example Bakery",
		"date_start": "2024-03", "is_current": "1", "date_end": ""}}
	tables["bullets"] = []any{map[string]any{"id": "1", "experience_id": "1", "body": "Baked bread."}}
	tables["skills"] = []any{map[string]any{"id": "1", "name": "Baking"}}
	doc["resumes"] = []any{map[string]any{"id": "1", "job_title": "Bakery", "template": "single", "lang": "en"}}
	doc["resume_items"] = []any{map[string]any{"resume_id": "1", "kind": "experiences", "item_id": "1"},
		map[string]any{"resume_id": "1", "kind": "bullets", "item_id": "1"}}
	file, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	db, err := LoadExport(file)
	if err != nil {
		t.Fatal(err)
	}
	for rid, skills := range map[string]int{"": 1, "1": 0} {
		d := printed(t, db, rid)
		if d.Name != "Sam Voorbeeld" || len(d.Jobs) != 1 || d.Jobs[0].Dates != "Mar 2024 - present" ||
			len(d.Jobs[0].Bullets) != 1 || len(d.Skills) != skills {
			t.Errorf("resume %q prints %+v", rid, d)
		}
		if _, _, err := renderResume(db, rid); err != nil {
			t.Errorf("resume %q does not render: %v", rid, err)
		}
	}
	if v := db.row("resumes", "1"); v["job_title"] != "Bakery" || v["template"] != "single" {
		t.Errorf("the version is %v", v)
	}
	if strings.Contains(string(db.Dump()), "changed by an AI") {
		t.Error("the guide of the file was kept")
	}
}
