package resume

import "strings"

// Every document starts with a short guide to itself. Someone can then hand an export to an AI,
// fill in the resume together and import the result, also when the resume is still empty and its
// lists show no field. The program only writes the guide: what a document holds there is ignored
// when it loads, and the next one is written fresh.

// guide is the "about" of a document.
type guide struct {
	What   string            `json:"what"`
	Source string            `json:"source"`
	Rules  []string          `json:"rules"`
	Fields map[string]string `json:"fields"` // what a row of each list can hold
}

const sourceURL = "https://github.com/CarloHalman/offgridresume"

var guideRules = []string{
	"Return the whole file as .json. The person reads it back with Import in OffGridResume, which replaces what is there.",
	"Use only facts the person gives. Ask when something is missing.",
	"profile holds the personal details. tables holds every entry, one list per section. fields below says what each can hold.",
	"Every value in profile, tables, resumes, resume_items and settings is text in quotes, numbers too. Yes is \"1\" and no is \"0\".",
	"A new entry or version needs an id: a whole number in quotes that its list does not use yet.",
	"A date is \"2024-03\" or \"2024\". Something that still runs has is_current \"1\" and an empty date_end.",
	"A bullet point belongs to one job through experience_id or to one study through education_id.",
	"archived \"1\" hides an entry in the full list without deleting it.",
	"resumes holds the saved versions, one per application. A version shows only the entries that have a row in resume_items. Every bullet point is an entry of its own, with kind \"bullets\", and needs its own row.",
	"Leave format, photo, seq, settings and this text as they are.",
}

// newGuide reads the fields from the same registry the editor draws its forms from, so the guide
// cannot name a field that is gone.
func newGuide() guide {
	line := func(fields []Field) string {
		var parts []string
		for _, f := range fields {
			if strings.HasPrefix(f.Kind, "old") {
				continue // kept for old documents, not offered for a new entry
			}
			p := f.Name + " = " + f.Label
			if f.Req {
				p += " (required)"
			}
			parts = append(parts, p)
		}
		return strings.Join(parts, ", ")
	}
	g := guide{What: "A resume made with OffGridResume, a resume builder that runs in the browser. This file holds all of it, and an AI may help to fill it in.",
		Source: sourceURL, Rules: guideRules, Fields: map[string]string{"profile": line(profileFields)}}
	for _, t := range poolTables {
		s, _ := sectionFor(t)
		g.Fields[t] = line(s.Fields)
	}
	g.Fields["bullets"] += ", experience_id = id of the job, education_id = id of the study"
	var looks, colours []string
	for _, t := range TemplateList() {
		looks = append(looks, t.Key)
	}
	for _, a := range accents {
		colours = append(colours, a.Value+" "+a.Hint)
	}
	g.Fields["resumes"] = "job_title = Name of the version (required), description = Description, template = " +
		strings.Join(looks, " or ") + ", accent = the code of a colour (" + strings.Join(colours, ", ") +
		"), lang = " + strings.Join(cvLanguages, " or ") + ", show_photo = 1 or 0"
	g.Fields["resume_items"] = "resume_id = id of the version, kind = name of the list the entry is in, item_id = id of the entry"
	return g
}
