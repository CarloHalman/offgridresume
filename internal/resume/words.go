package resume

import (
	"fmt"
	"strings"
)

// The words a rendered resume needs that nobody types: section headings, month abbreviations, and
// the two the date formatter produces. English, compiled in, and that is the whole of it.
//
// This used to be a locale system: a `locales` table, a `_i18n` JSON column beside every
// translatable field, and a per-resume language. It came out at 0.17.0 because a resume in another
// language is not this resume translated. The conventions differ, what an employer expects
// differs, and the sentences end up written from scratch anyway. So a second language is a
// second set of entries you write yourself, not a second column the program manages for you.
var words = map[string]string{
	"work":        "Work experience",
	"education":   "Education",
	"skills":      "Key skills and strengths",
	"profile":     "Profile",
	"contact":     "Contact",
	"languages":   "Languages",
	"activities":  "Activities and interests",
	"credentials": "Licences and certificates",
	"present":     "present",
	"expected":    "expected completion ",
}

// atsWords are the headings the plain ATS template uses in place of the ones above. A
// keyword search matches the literal string, so "Key skills and strengths" is a heading that
// reads well and matches nothing; "Skills" is the one an extractor and a recruiter's search
// both know. The other two templates keep the friendlier wording, because a person reads
// those.
var atsWords = map[string]string{
	"profile":     "Summary",
	"skills":      "Skills",
	"credentials": "Licences and certifications",
	"activities":  "Activities",
}

// atsWord falls through to word for every heading that is already the canonical one:
// "Work experience", "Education", "Languages".
func atsWord(key string) string {
	if s, ok := atsWords[key]; ok {
		return s
	}
	return word(key)
}

var months = []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun",
	"Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

// word is what the templates call for a heading. A missing key returns empty rather than
// panicking: a blank heading is survivable, a crash halfway through a render is not.
func word(key string) string { return words[key] }

// word and atsWord on *ResumeData are what the three templates actually call (render_double.go,
// render_single.go, render_ats.go bind t to one of these rather than to the plain functions
// above), so the words a page prints are asked of the resume being drawn rather than of the
// package.
func (d *ResumeData) word(key string) string { return word(key) }

func (d *ResumeData) atsWord(key string) string { return atsWord(key) }

// fmtDate turns the stored 'YYYY-MM' or 'YYYY' into display text. Anything else is passed
// through, so a hand-typed value still renders as typed.
func fmtDate(s string) string {
	y, m, ok := strings.Cut(s, "-")
	if !ok {
		return s
	}
	var n int
	if _, err := fmt.Sscanf(m, "%d", &n); err != nil || n < 1 || n > 12 {
		return s
	}
	return months[n-1] + " " + y
}

func dateRange(start, end string, current bool) string {
	s := fmtDate(start)
	switch {
	case current:
		return strings.TrimSpace(s + " - " + word("present"))
	case end == "":
		return s
	case s == "":
		return fmtDate(end)
	}
	return s + " - " + fmtDate(end)
}
