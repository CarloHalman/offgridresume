package resume

import (
	"fmt"
	"strings"
)

// The words a rendered resume prints that nobody types: section headings, short month names and
// the words the dates are built from, in every language a CV can be printed in (cvLanguages in
// store.go). This file is the one place they live.
//
// Keys every list carries:
//
//	work, education, skills, profile, contact, languages, activities, credentials  headings
//	present   the open end of a date range ("Mar 2024 - present")
//	expected  before the expected end of a study ("expected completion Jul 2029")
//	until     before the expiry of a licence ("until Jun 2030")
//	doctitle  the first word of the PDF title, which a file browser shows
//
// ats holds the headings the plain ATS template uses where they differ from words: a keyword
// search matches the literal string, so the friendlier English wording loses there. A language
// whose headings are already the plain ones has none.
//
// The months are short forms without a full stop, three letters where the language allows it,
// the way the English list shortens them. Each list's widest date pair fits the 32mm date
// column (TestDateColumnFitsEveryLanguage).
type wordList struct {
	words  map[string]string
	ats    map[string]string
	months [12]string
}

var wordLists = map[string]wordList{
	"en": {
		words: map[string]string{
			"work": "Work experience", "education": "Education",
			"skills": "Key skills and strengths", "profile": "Profile", "contact": "Contact",
			"languages": "Languages", "activities": "Activities and interests",
			"credentials": "Licences and certificates",
			"present":     "present", "expected": "expected completion", "until": "until",
			"doctitle": "resume",
		},
		ats: map[string]string{
			"profile": "Summary", "skills": "Skills",
			"credentials": "Licences and certifications", "activities": "Activities",
		},
		months: [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun",
			"Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	},
	"nl": {
		words: map[string]string{
			"work": "Werkervaring", "education": "Opleidingen", "skills": "Vaardigheden",
			"profile": "Profiel", "contact": "Contact", "languages": "Talen",
			"activities": "Nevenactiviteiten", "credentials": "Certificaten",
			"present": "heden", "expected": "verwachte afronding", "until": "geldig tot",
			"doctitle": "cv",
		},
		months: [12]string{"jan", "feb", "mrt", "apr", "mei", "jun",
			"jul", "aug", "sep", "okt", "nov", "dec"},
	},
	"fr": {
		words: map[string]string{
			"work": "Expérience professionnelle", "education": "Formation",
			"skills": "Compétences", "profile": "Profil", "contact": "Contact",
			"languages": "Langues", "activities": "Activités",
			"credentials": "Certificats et permis",
			"present":     "en cours", "expected": "fin prévue", "until": "jusqu'à",
			"doctitle": "CV",
		},
		months: [12]string{"jan", "fév", "mar", "avr", "mai", "juin",
			"juil", "août", "sep", "oct", "nov", "déc"},
	},
	"de": {
		words: map[string]string{
			"work": "Berufserfahrung", "education": "Ausbildung", "skills": "Kenntnisse",
			"profile": "Profil", "contact": "Kontakt", "languages": "Sprachen",
			"activities": "Aktivitäten", "credentials": "Zertifikate und Lizenzen",
			"present": "heute", "expected": "voraussichtlicher Abschluss", "until": "gültig bis",
			"doctitle": "Lebenslauf",
		},
		months: [12]string{"Jan", "Feb", "Mär", "Apr", "Mai", "Jun",
			"Jul", "Aug", "Sep", "Okt", "Nov", "Dez"},
	},
	"es": {
		words: map[string]string{
			"work": "Experiencia laboral", "education": "Formación", "skills": "Habilidades",
			"profile": "Perfil", "contact": "Contacto", "languages": "Idiomas",
			"activities": "Actividades", "credentials": "Certificados y licencias",
			"present": "actualidad", "expected": "finalización prevista", "until": "hasta",
			"doctitle": "currículum",
		},
		months: [12]string{"ene", "feb", "mar", "abr", "may", "jun",
			"jul", "ago", "sep", "oct", "nov", "dic"},
	},
	"it": {
		words: map[string]string{
			"work": "Esperienza professionale", "education": "Istruzione e formazione",
			"skills": "Competenze", "profile": "Profilo", "contact": "Contatti",
			"languages": "Lingue", "activities": "Attività",
			"credentials": "Certificazioni e abilitazioni",
			"present":     "oggi", "expected": "conclusione prevista", "until": "fino a",
			"doctitle": "curriculum",
		},
		months: [12]string{"gen", "feb", "mar", "apr", "mag", "giu",
			"lug", "ago", "set", "ott", "nov", "dic"},
	},
	"pt": {
		words: map[string]string{
			"work": "Experiência profissional", "education": "Formação",
			"skills": "Competências", "profile": "Perfil", "contact": "Contacto",
			"languages": "Idiomas", "activities": "Atividades",
			"credentials": "Certificados e licenças",
			"present":     "atual", "expected": "conclusão prevista", "until": "válido até",
			"doctitle": "currículo",
		},
		months: [12]string{"jan", "fev", "mar", "abr", "mai", "jun",
			"jul", "ago", "set", "out", "nov", "dez"},
	},
	"pl": {
		words: map[string]string{
			"work": "Doświadczenie zawodowe", "education": "Wykształcenie",
			"skills": "Umiejętności", "profile": "Profil", "contact": "Kontakt",
			"languages": "Języki", "activities": "Aktywność dodatkowa",
			"credentials": "Certyfikaty i uprawnienia",
			"present":     "obecnie", "expected": "planowane ukończenie", "until": "ważne do",
			"doctitle": "CV",
		},
		months: [12]string{"sty", "lut", "mar", "kwi", "maj", "cze",
			"lip", "sie", "wrz", "paź", "lis", "gru"},
	},
}

// wordsOf is the list for a language code, English for one it does not know.
func wordsOf(lang string) wordList {
	if l, ok := wordLists[lang]; ok {
		return l
	}
	return wordLists["en"]
}

// word is one fixed word in a language. A missing key returns empty rather than panicking: a
// blank heading is survivable, a crash halfway through a render is not.
func word(lang, key string) string { return wordsOf(lang).words[key] }

// atsWord falls through to word for every heading that is already the plain one.
func atsWord(lang, key string) string {
	if s, ok := wordsOf(lang).ats[key]; ok {
		return s
	}
	return word(lang, key)
}

// word and atsWord on *ResumeData are what the three templates call, so the words a page prints
// come from the resume being drawn and never from the package.
func (d *ResumeData) word(key string) string { return word(d.Lang, key) }

func (d *ResumeData) atsWord(key string) string { return atsWord(d.Lang, key) }

// fmtDate turns a stored 'YYYY-MM' into "Mar 2024" in the given language. A bare 'YYYY' prints
// as the year. Anything else is passed through, so a hand-typed value still renders as typed.
func fmtDate(lang, s string) string {
	y, m, ok := strings.Cut(s, "-")
	if !ok {
		return s
	}
	var n int
	if _, err := fmt.Sscanf(m, "%d", &n); err != nil || n < 1 || n > 12 {
		return s
	}
	return wordsOf(lang).months[n-1] + " " + y
}

// dateRange is the date text of a job, a study or an activity.
func dateRange(lang, start, end string, current bool) string {
	s := fmtDate(lang, start)
	switch {
	case current && s == "":
		return word(lang, "present")
	case current:
		return s + " - " + word(lang, "present")
	case end == "":
		return s
	case s == "":
		return fmtDate(lang, end)
	}
	return s + " - " + fmtDate(lang, end)
}

// foldLatin replaces the letters the page font cannot print with their base letter. The core
// Helvetica and Times fonts are encoded as Windows-1252, which has no ą, ł or ś: without this
// they print as a full stop, so "Doświadczenie" came out as "Do.wiadczenie". Letters 1252 does
// carry (é, ö, ñ, š, ž) are left alone.
var foldLatin = strings.NewReplacer(
	"ą", "a", "ć", "c", "ę", "e", "ł", "l", "ń", "n", "ś", "s", "ź", "z", "ż", "z",
	"Ą", "A", "Ć", "C", "Ę", "E", "Ł", "L", "Ń", "N", "Ś", "S", "Ź", "Z", "Ż", "Z",
	"ă", "a", "ș", "s", "ş", "s", "ț", "t", "ţ", "t", "Ă", "A", "Ș", "S", "Ş", "S", "Ț", "T",
	"č", "c", "ď", "d", "ě", "e", "ň", "n", "ř", "r", "ť", "t", "ů", "u",
	"Č", "C", "Ď", "D", "Ě", "E", "Ň", "N", "Ř", "R", "Ť", "T", "Ů", "U",
	"ő", "o", "ű", "u", "Ő", "O", "Ű", "U", "ğ", "g", "ı", "i", "İ", "I", "Ğ", "G",
).Replace
