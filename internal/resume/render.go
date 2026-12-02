package resume

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/go-pdf/fpdf"
)

const (
	mT, mB = 12.0, 12.0
	mL, mR = 15.0, 15.0
	lead   = 3.85
)

// Accents are a short list rather than a colour wheel: every one of them is dark enough to
// print, and none of them relies on hue alone to carry meaning.
// Six accents, all dark enough to read as text: measured against white, the lowest is 7.6:1
// and the rest are above 8:1, so a heading in any of them survives a grey office printer.
// Brown and deep red left at 0.18.0: they differ from each other, and from slate, almost
// only in the red-green channel, which is the channel a deuteran reader does not have. What
// is here separates by lightness and on the blue-yellow axis instead, and every swatch
// carries its name, so nothing is chosen by hue alone.
// Ordered left to right from no colour at all to the most of it. Deliberately not a hue chain:
// the palette stays on the blue-yellow axis and on lightness, which survive red-green colour
// vision deficiency.
var accents = []Option{
	{"1a1a1a", "Charcoal"},
	{"2f4f4f", "Slate"},
	{"1f4e79", "Deep blue"},
	{"115e59", "Teal"},
	{"4b2e5e", "Plum"},
	{"6b2737", "Burgundy"},
}

// defaultAccent is what a fresh install, and any version whose stored colour is no longer in
// the palette, falls back to. All six print as text at 7.6:1 and up on white.
const defaultAccent = "1f4e79"

// knownAccent reports whether a stored hex is still one of the six. An accent that is not
// cannot be shown as selected in the picker, so the row of swatches comes up with none of them
// marked and no way to tell what the page is using. comeForward resets it rather than leave it.
func knownAccent(hex string) bool {
	for _, a := range accents {
		if a.Value == hex {
			return true
		}
	}
	return false
}

// wash mixes a colour with white, f being how much of the colour survives. The two column
// template tints its rail with wash(accent, 0.08) instead of a neutral grey, so the panel
// belongs to the accent that is already on the page. Decoration only: at 8% it carries no
// meaning by itself, which is the rule, and it stays light enough
// that 9pt text on top of it keeps its contrast on a grey office printer.
func wash(c [3]int, f float64) [3]int {
	var out [3]int
	for i, v := range c {
		out[i] = int(255 - (255-float64(v))*f)
	}
	return out
}

func accentRGB(hex string) [3]int {
	var r, g, b int
	if _, err := fmt.Sscanf(hex, "%02x%02x%02x", &r, &g, &b); err != nil {
		return accentRGB(defaultAccent)
	}
	return [3]int{r, g, b}
}

var (
	accent = [3]int{31, 78, 121}   // #1F4E79
	ink    = [3]int{26, 26, 26}    // #1A1A1A
	panel  = [3]int{232, 232, 233} // grey rail
	muted  = [3]int{90, 95, 102}
)

// Template is the catalogue entry plus the code that draws it. The templates table is
// upserted from this map on open, so the DB can never offer a format the binary lacks.
type Template struct {
	Name        string
	Description string
	HasPhoto    bool
	Draw        func(*doc, *ResumeData)
}

// Three templates, three jobs. Not three looks: each one is the best answer to a different
// question, and which one you pick is a decision about the reader, not about taste.
var templates = map[string]Template{
	"double": {
		Name:        "Double column",
		Description: "The best looking of the three. Rail with your photo, work history beside it.",
		HasPhoto:    true,
		Draw:        drawDouble,
	},
	"single": {
		Name:        "Single column",
		Description: "One reading order, laid out for a person, photo top left. Still ATS safe.",
		HasPhoto:    true,
		Draw:        drawSingle,
	},
	"ats": {
		Name:        "Plain ATS",
		Description: "Plain text, no colour, no photo ever. For a portal you do not trust.",
		HasPhoto:    false,
		Draw:        drawATS,
	},
}

// TemplateList is the catalogue in a fixed order, for the picker.
func TemplateList() []struct {
	Key string
	Template
} {
	out := []struct {
		Key string
		Template
	}{}
	// best looking first, plainest last: the order you would work down if you had to choose
	// without reading the descriptions
	for _, k := range []string{"double", "single", "ats"} {
		out = append(out, struct {
			Key string
			Template
		}{k, templates[k]})
	}
	return out
}

// Render produces the PDF for one loaded resume. Metadata says only what we mean it to say:
// a Word or Google Docs export leaks its filename and renderer, this does not.
func Render(d *ResumeData, key string) (*fpdf.Fpdf, error) {
	pdf, _, err := renderReport(d, key)
	return pdf, err
}

// renderReport is Render that also says which items did not fit on the page: the names of the
// side column items of the double column template that were drawn below the foot of the page,
// where nobody sees them. The other two templates flow onto a new page and never lose one, so
// for them the list is always empty. The editor shows a warning when it is not.
func renderReport(d *ResumeData, key string) (*fpdf.Fpdf, []string, error) {
	t, ok := templates[key]
	if !ok {
		return nil, nil, fmt.Errorf("unknown template %q", key)
	}
	accent = accentRGB(d.Accent)
	pdf := fpdf.New("P", "mm", "A4", "")
	// Without this fpdf writes the font resource dictionary in Go map order, which is
	// randomised per range, so two renders of the same rows differed in a few dozen bytes.
	// Same page, but it made "the preview and the export are the same bytes" untrue.
	pdf.SetCatalogSort(true)
	pdf.SetMargins(mL, mT, mR)
	pdf.SetAutoPageBreak(true, mB)
	pdf.SetTitle(word(d.Lang, "doctitle")+" "+d.Name, true)
	pdf.SetAuthor(d.Name, true)
	pdf.SetCreator("", false)
	pdf.SetSubject("", false)
	pdf.SetKeywords("", false)
	pdf.SetProducer("", false)
	// /Lang in the catalog: cheap, and it tells a reader which language to parse.
	pdf.SetLang(cleanLang(d.Lang))
	// No XMP. fpdf writes the metadata object but never references it from the catalog, so
	// `pdfinfo` reports "Metadata Stream: no" and no reader ever sees it. The Info dictionary
	// carries Title and Author, and resume.json carries everything structured.
	// The same rows again as structured data, for extractors that read embedded files.
	pdf.SetAttachments([]fpdf.Attachment{{
		Filename:    "resume.json",
		Description: "JSON Resume (jsonresume.org) representation of this resume",
		Content:     jsonResume(d),
	}})
	pdf.AddPage()

	tr := pdf.UnicodeTranslatorFromDescriptor("")
	doc := &doc{pdf: pdf, tr: func(s string) string { return tr(foldLatin(s)) }}
	doc.rgb(ink)
	t.Draw(doc, d)
	return pdf, doc.unfit, pdf.Error()
}

// ---------- drawing helpers, ported unchanged from layout-proto/proto2.go ----------

type doc struct {
	pdf  *fpdf.Fpdf
	tr   func(string) string
	x, w float64 // current column
	// unfit names the side column items that ended below the foot of the page; see renderReport.
	unfit []string
}

// noteUnfit records label when what was just drawn ended below the foot of the page. Only the
// side column can do that: it is drawn with automatic page breaks off, so an item that does not
// fit goes on down past the page instead of onto a new one.
func (d *doc) noteUnfit(label string) {
	if _, ph := d.pdf.GetPageSize(); label != "" && d.pdf.GetY() > ph {
		d.unfit = append(d.unfit, label)
	}
}

func (d *doc) col(x, w float64) {
	d.x, d.w = x, w
	d.pdf.SetLeftMargin(x)
	d.pdf.SetRightMargin(210 - x - w)
	d.pdf.SetX(x)
}

func (d *doc) rgb(c [3]int) { d.pdf.SetTextColor(c[0], c[1], c[2]) }

// fitName is the size a name is set at, and the lines it prints on. The name is ONE text run
// (see name below), so a name too wide for its column is made smaller until it fits, in steps
// of half a point, instead of being split over two runs or cut at the page edge. Only a name
// that still does not fit at the floor size wraps. The caller sets the font before it calls.
func (d *doc) fitName(s, family, style string, size, floor, w float64) (float64, [][]byte) {
	text := d.tr(s)
	for sz := size; sz >= floor; sz -= 0.5 {
		d.pdf.SetFont(family, style, sz)
		if d.pdf.GetStringWidth(text) <= w {
			return sz, [][]byte{[]byte(text)}
		}
	}
	d.pdf.SetFont(family, style, floor)
	lines := d.pdf.SplitLines([]byte(text), w)
	if len(lines) == 0 {
		lines = [][]byte{nil}
	}
	return floor, lines
}

// name is drawn as ONE text run in uniform caps. Splitting it into a large initial plus a
// smaller remainder produced true small caps, but Ghostscript then re-ordered the cells and
// extracted every remainder before any initial: "JANE ROBERTS" came back as "ANE OBERTS J R",
// destroying the single most important field on the page.
// Do not split this call: two text runs make the name unrecoverable to a parser.
// The size and the lines come from fitName.
func (d *doc) name(lines [][]byte, size float64) {
	d.pdf.SetFont("Times", "", size)
	for _, line := range lines {
		d.pdf.SetX(d.x)
		d.pdf.CellFormat(d.w, size*0.42, string(line), "", 1, "L", false, 0, "")
	}
}

// mainSection: heading plus a full-width accent rule.
func (d *doc) mainSection(title string) { d.sectionHead(title, 10.5) }

// sectionHead is mainSection with the heading size supplied: the single column template sets
// its headings a step larger than the two column one, because it has no rail to break the
// page up and the hierarchy has to come from the type alone.
func (d *doc) sectionHead(title string, size float64) {
	d.pdf.Ln(2.6)
	d.rgb(ink)
	d.pdf.SetFont("Helvetica", "B", size)
	d.pdf.SetX(d.x)
	d.pdf.CellFormat(d.w, 5, d.tr(title), "", 1, "L", false, 0, "")
	y := d.pdf.GetY() + 0.4
	d.pdf.SetDrawColor(accent[0], accent[1], accent[2])
	d.pdf.SetLineWidth(0.3)
	d.pdf.Line(d.x, y, d.x+d.w, y)
	d.pdf.Ln(1.6)
}

// railSection: smaller accent heading, no rule. A short rule under each one was tried at
// 0.19.0 and taken straight back out: six of them down a narrow rail is clutter, and the
// accent on the heading already does the separating.
func (d *doc) railSection(title string) {
	d.pdf.Ln(3)
	d.rgb(accent)
	d.pdf.SetFont("Helvetica", "B", 9)
	d.pdf.SetX(d.x)
	d.pdf.CellFormat(d.w, 4.4, d.tr(title), "", 1, "L", false, 0, "")
	d.rgb(ink)
	d.pdf.Ln(0.6)
}

func (d *doc) body(s string, size float64) {
	if s == "" {
		return
	}
	d.pdf.SetFont("Helvetica", "", size)
	d.pdf.SetX(d.x)
	d.pdf.MultiCell(d.w, lead, d.tr(s), "", "L", false)
}

type contactLine struct{ text, href string }

// shortenURL drops the scheme, a leading "www.", and a trailing slash from a URL, so the
// printed text reads the way people write a URL on paper ("linkedin.com/in/x") instead of the
// raw stored value ("https://www.linkedin.com/in/x/"). The href kept alongside it in
// contactLine is untouched, so what is clickable stays the full working address.
func shortenURL(u string) string {
	s := strings.TrimSpace(u)
	for _, scheme := range []string{"https://", "http://"} {
		if len(s) >= len(scheme) && strings.EqualFold(s[:len(scheme)], scheme) {
			s = s[len(scheme):]
			break
		}
	}
	s = strings.TrimPrefix(s, "www.")
	return strings.TrimSuffix(s, "/")
}

// shortenURLsIn applies shortenURL to every http(s) URL found inside a free-form line (an
// extra line such as "GitHub: https://github.com/example"), leaving the rest of the
// text, including its label, untouched.
func shortenURLsIn(s string) string {
	for _, scheme := range []string{"https://", "http://"} {
		for {
			i := strings.Index(s, scheme)
			if i < 0 {
				break
			}
			rest := s[i:]
			end := strings.IndexAny(rest, " \t\n")
			if end < 0 {
				end = len(rest)
			}
			s = s[:i] + shortenURL(rest[:end]) + rest[end:]
		}
	}
	return s
}

// contactLinks derives every href from the stored value, so the DB holds one copy of each
// fact and the link can never drift from the text. The visible text always spells out the
// full number, address or URL, never "click here": a text-only extractor must lose nothing.
// It is shortened for print (scheme, "www." and a trailing slash stripped) but never
// truncated, so nothing here loses information; wrapContact is what actually keeps a long
// result inside its column.
func contactLinks(d *ResumeData) []contactLine {
	var out []contactLine
	if d.Phone != "" {
		out = append(out, contactLine{d.Phone, telHref(d.Phone)})
	}
	if d.Email != "" {
		out = append(out, contactLine{d.Email, "mailto:" + d.Email})
	}
	// City only, unless a street or a postcode is filled in: then the street on one line and
	// the postcode with the city on the next. Every part is optional, and an empty one adds
	// nothing, so no blank line can put a Contact heading over nothing.
	street := strings.TrimSpace(d.Street)
	town := strings.TrimSpace(d.City)
	if pc := strings.TrimSpace(d.Postcode); pc != "" {
		town = strings.TrimSpace(pc + " " + town)
	}
	if street != "" {
		out = append(out, contactLine{street, ""})
	}
	if place := joinNonEmpty(", ", town, strings.TrimSpace(d.Country)); place != "" {
		out = append(out, contactLine{place, ""})
	}
	for _, u := range []string{d.LinkedIn, d.Website} {
		if u != "" {
			out = append(out, contactLine{shortenURL(u), webHref(u)})
		}
	}
	for _, e := range d.ExtraLines {
		out = append(out, contactLine{shortenURLsIn(e), extraLineHref(e)})
	}
	return out
}

// nextNumber matches what ends the first phone number of a value: a slash, semicolon, comma,
// bar or ampersand, the words "or" and "and", and an extension written "ext", "extension" or "x9".
var nextNumber = regexp.MustCompile(`(?i)[/;,|&]|\b(?:or|and)\b|\bext|\bx\s*\d`)

// telHref is the tel: link for a phone number as people write it. Only the digits and a leading
// plus are kept. A "tel:" typed in front is dropped, and a plus inside a bracket, as in
// "(+31) 6 1234 5678", still counts. After a country code the trunk 0 written in brackets, as in
// "+31 (0)6 1234 5678", is dropped, because it is not dialled from abroad; without a country
// code the 0 is part of the number and stays. One link dials one number, so an extension or a
// second number after a separator is left out of the link and still prints.
func telHref(phone string) string {
	p := strings.TrimSpace(phone)
	if len(p) >= 4 && strings.EqualFold(p[:4], "tel:") {
		p = strings.TrimSpace(p[4:])
	}
	if loc := nextNumber.FindStringIndex(p); loc != nil {
		p = p[:loc[0]]
	}
	plus := false
	for _, r := range p {
		if r == '+' {
			plus = true
		}
		if r >= '0' && r <= '9' || r == '+' {
			break
		}
	}
	if plus {
		p = strings.NewReplacer("(0)", "", "( 0 )", "").Replace(p)
	}
	var b strings.Builder
	for _, r := range p {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	if plus {
		return "tel:+" + b.String()
	}
	return "tel:" + b.String()
}

// webHref is the link for a website or profile address, or "" when the value is not one. The
// scheme is matched without regard to case and never doubled, "https://" is added when there
// is none (including for a host that merely starts with "http", such as httpbin.org), and a
// host without a dot is no address: a link to it would be dead or relative, so the value
// prints as plain text instead.
func webHref(u string) string {
	u = strings.TrimSpace(u)
	scheme, rest := "https://", u
	for _, sc := range []string{"https://", "http://"} {
		if len(u) >= len(sc) && strings.EqualFold(u[:len(sc)], sc) {
			scheme, rest = strings.ToLower(sc), u[len(sc):]
			break
		}
	}
	host, tail := rest, ""
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host, tail = host[:i], host[i:]
	}
	port := ""
	if i := strings.LastIndex(host, ":"); i >= 0 { // a port
		if _, err := strconv.Atoi(host[i+1:]); err != nil {
			return ""
		}
		host, port = host[:i], host[i:]
	}
	if !strings.Contains(host, ".") || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") ||
		strings.Contains(host, "..") || strings.ContainsAny(rest, " \t\n") {
		return ""
	}
	for _, r := range host {
		if r != '.' && r != '-' && !unicode.IsDigit(r) && !unicode.IsLetter(r) {
			return ""
		}
	}
	return scheme + asciiHost(host) + port + escapeNonASCII(tail)
}

// asciiHost is a host name a PDF link can carry: a label with a letter beyond ASCII becomes its
// "xn--" form, so "münchen.de" links to "xn--mnchen-3ya.de". Such a label has no capitals, as
// the name system folds them; a plain ASCII label stays as typed.
func asciiHost(host string) string {
	labels := strings.Split(host, ".")
	for i, l := range labels {
		if strings.ContainsFunc(l, func(r rune) bool { return r > unicode.MaxASCII }) {
			labels[i] = "xn--" + punycode(strings.ToLower(l))
		}
	}
	return strings.Join(labels, ".")
}

// escapeNonASCII writes every byte beyond ASCII as %XX, which is how a web address carries a
// path such as "/über".
func escapeNonASCII(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] < 0x80 {
			b.WriteByte(s[i])
		} else {
			fmt.Fprintf(&b, "%%%02X", s[i])
		}
	}
	return b.String()
}

// hostWithPath reports whether w is a web address without a scheme: a host with at least one
// dot, then a path, such as "github.com/example". A bare "example.com" is left alone, because a
// dotted word with no path is as likely to be an abbreviation as a site.
func hostWithPath(w string) bool {
	i := strings.Index(w, "/")
	if i <= 0 {
		return false
	}
	host := w[:i]
	if !strings.Contains(host, ".") || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") || strings.Contains(host, "..") {
		return false
	}
	for _, r := range host {
		if r != '.' && r != '-' && (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return true
}

// extraLineHref is the link an extra line carries when it holds a web address: the first word
// that starts with http:// or https://, with www., or that is a host followed by a path. The
// line is printed as it is, so the label stays; only the link behind it is added.
func extraLineHref(line string) string {
	for _, w := range strings.Fields(line) {
		w = strings.TrimRight(w, ".,;:)")
		switch {
		case strings.HasPrefix(w, "https://") || strings.HasPrefix(w, "http://"):
			return w
		case strings.HasPrefix(w, "www.") && strings.Contains(w[4:], "."):
			return "https://" + w
		case hostWithPath(w):
			return "https://" + w
		}
	}
	return ""
}

func (d *doc) railContact(resume *ResumeData) {
	d.pdf.SetFont("Helvetica", "", 8.4)
	for _, c := range contactLinks(resume) {
		if c.href != "" {
			d.rgb(accent)
		} else {
			d.rgb(ink)
		}
		for _, line := range d.wrapContact(c.text, d.w) {
			d.pdf.SetX(d.x)
			d.pdf.CellFormat(d.w, lead, line, "", 1, "L", false, 0, c.href)
		}
		d.noteUnfit(c.text)
	}
	d.rgb(ink)
}

// entry draws a role or a study: title left, dates right on the SAME line. That pairing is
// what a content-stream extractor sees, so it must stay one line. A title too long for the
// room left of the dates wraps inside that room, the way certLine does, and the dates stay
// on its first line. The organisation and place line wraps inside the margin too.
func (d *doc) entry(j Job) {
	p := d.pdf
	dates := d.tr(j.Dates)
	// The dates column is 32mm. A free text date wider than that takes the room it needs, up
	// to half the width, and a longer one prints on lines of its own under the title.
	p.SetFont("Helvetica", "", 8.8)
	dw, stacked := 32.0, false
	if w := p.GetStringWidth(dates) + 1; w > dw {
		if w <= d.w/2 {
			dw = w
		} else {
			stacked = true
		}
	}
	avail := d.w
	if dates != "" && !stacked {
		avail = d.w - dw
	}
	p.SetFont("Helvetica", "B", 10)
	lines := p.SplitLines([]byte(d.tr(j.Role)), avail)
	if len(lines) == 0 {
		lines = [][]byte{nil}
	}
	for i, line := range lines {
		p.SetX(d.x)
		if i == 0 && !stacked {
			p.CellFormat(d.w-dw, 4.5, string(line), "", 0, "L", false, 0, "")
			d.rgb(muted)
			p.SetFont("Helvetica", "", 8.8)
			p.CellFormat(dw, 4.5, dates, "", 1, "R", false, 0, "")
			d.rgb(ink)
			p.SetFont("Helvetica", "B", 10)
			continue
		}
		p.CellFormat(d.w, 4.5, string(line), "", 1, "L", false, 0, "")
	}
	if stacked {
		d.rgb(muted)
		p.SetFont("Helvetica", "", 8.8)
		p.SetX(d.x)
		p.MultiCell(d.w, 4.2, dates, "", "R", false)
		d.rgb(ink)
	}
	sub := j.Org
	if j.Place != "" {
		sub += ", " + j.Place
	}
	if sub != "" {
		p.SetFont("Helvetica", "I", 9)
		p.SetX(d.x)
		p.MultiCell(d.w, 4.1, d.tr(sub), "", "L", false)
	}
	d.entryText(j, 9.5, "•")
	p.Ln(1.2)
}

// activityJob is an activity in the shape of a job: the role as the title, the organisation
// under it. The title goes under it too when it says something the role and organisation do
// not, so nothing typed is lost.
func activityJob(a Activity) Job {
	j := Job{Role: a.Role, Org: a.Org, Dates: a.Dates, Body: a.Body}
	switch {
	case j.Role == "":
		j.Role = a.Title
	case a.Title != "" && !strings.EqualFold(a.Title, a.Role) && !strings.EqualFold(a.Title, a.Org):
		j.Org = joinNonEmpty(", ", a.Title, a.Org)
	}
	return j
}

// activityItem is a plain activity as the one line it has always printed as.
func activityItem(a Activity) string { return activityLine(a.Title, a.Body) }

// joinNonEmpty joins the parts that are not empty.
func joinNonEmpty(sep string, parts ...string) string {
	var keep []string
	for _, p := range parts {
		if p != "" {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, sep)
}

// entryText is the part of a job or a study under its title: the text, then the bullets. Either
// may be empty, and an empty one takes no space.
func (d *doc) entryText(j Job, size float64, mark string) {
	if j.Body != "" {
		d.body(j.Body, size)
		if len(j.Bullets) > 0 {
			d.pdf.Ln(0.8)
		}
	}
	for _, b := range j.Bullets {
		d.bulletAs(mark, b, size)
	}
}

// columns lays a list out in `cols` columns, filled column by column so the reading order
// is the same as a single list would have had. Built for skills: short items that rarely
// wrap, so a plain row count sizes the grid closely enough without reimplementing MultiCell.
func (d *doc) columns(items []string, cols int, draw func(string)) {
	if len(items) == 0 {
		return
	}
	rows := (len(items) + cols - 1) / cols
	colW := d.w / float64(cols)
	x0, w0, y0 := d.x, d.w, d.pdf.GetY()
	maxY := y0
	for c := 0; c < cols; c++ {
		d.col(x0+float64(c)*colW, colW-4)
		d.pdf.SetY(y0)
		for r := 0; r < rows; r++ {
			i := c*rows + r
			if i >= len(items) {
				break
			}
			draw(items[i])
		}
		if y := d.pdf.GetY(); y > maxY {
			maxY = y
		}
	}
	d.col(x0, w0)
	d.pdf.SetY(maxY)
}

// credentials is the one list a reader screens for: licences first, because a building site,
// a hospital and a courtroom filter on those before anything else is read, then certificates.
// They were two sections until 0.19.0 and read as two half-empty ones; a certificate and a
// licence are the same kind of fact to whoever is checking, so they share a heading and a
// list. Both go through certLine, so the name is bold and the year or expiry is right
// aligned on the same line whichever table it came from.
func credentials(resume *ResumeData) []string {
	return append(append([]string{}, resume.Licences...), resume.Certs...)
}

// pinnedTop reports whether this resume wants the credential block above work experience.
func (resume *ResumeData) pinnedTop() bool { return resume.PinTop == "licences" }

// sections is the order the sections below the profile print in: Order, completed with any
// section it leaves out. Load sets PinTop from Order, so the two agree; a caller that sets
// PinTop by hand moves the credentials to the front, or back to their usual place.
func (resume *ResumeData) sections() []string {
	order := cleanOrder(strings.Join(resume.Order, ","))
	switch first := credentialsFirst(order); {
	case resume.pinnedTop() && !first:
		order = moveOrderKey(order, "licences", true)
	case !resume.pinnedTop() && first:
		order = moveOrderKey(order, "licences", false)
	}
	return order
}

// showPhoto reports whether the page carries a photo: only when one was uploaded and this
// resume asks for it. There is no stand-in picture.
func (resume *ResumeData) showPhoto() bool { return resume.ShowPhoto && len(resume.Photo) > 0 }

// certLine splits "Name (2024)" into a bold name with the year right-aligned on the same
// line, the pairing doc.entry uses for a role and its dates, instead of the name on one line
// and the year alone on the next. A certificate without a year is just the bold name.
func (d *doc) certLine(s string) {
	name, date := splitCert(s)
	// The name wraps. CellFormat does not, so a long registration used to print straight
	// through the year and off the right margin, where it was clipped mid-word. The width it
	// wraps inside already excludes the year's column, so a second line starts under the first
	// rather than beside the number.
	lines, avail := d.certNameLines(name, date, d.w)
	for i, line := range lines {
		d.pdf.SetX(d.x)
		if i == 0 && date != "" {
			d.pdf.CellFormat(avail, 4.3, string(line), "", 0, "L", false, 0, "")
			d.rgb(muted)
			d.pdf.SetFont("Helvetica", "", 8.8)
			d.pdf.CellFormat(32, 4.3, d.tr(date), "", 1, "R", false, 0, "")
			d.rgb(ink)
			d.pdf.SetFont("Helvetica", "B", 9.6)
			continue
		}
		d.pdf.CellFormat(avail, 4.3, string(line), "", 1, "L", false, 0, "")
	}
	d.pdf.Ln(0.8)
}

// splitCert splits "Name (2024)" into the name and the text in the last parenthesis.
func splitCert(s string) (name, date string) {
	if i := strings.LastIndex(s, "("); i > 0 && strings.HasSuffix(s, ")") {
		return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+1 : len(s)-1])
	}
	return s, ""
}

// certNameLines wraps a credential's name for a column w wide, leaving room for the date.
func (d *doc) certNameLines(name, date string, w float64) (lines [][]byte, avail float64) {
	d.pdf.SetFont("Helvetica", "B", 9.6)
	avail = w
	if date != "" {
		avail = w - 32
	}
	lines = d.pdf.SplitLines([]byte(d.tr(name)), avail)
	if len(lines) == 0 {
		lines = [][]byte{nil}
	}
	return lines, avail
}

// certHeight is the height certLine takes for s in a column w wide.
func (d *doc) certHeight(s string, w float64) float64 {
	name, date := splitCert(s)
	lines, _ := d.certNameLines(name, date, w)
	return float64(len(lines))*4.3 + 0.8
}

// bulletAs draws one bullet point with the marker and the size supplied. The ATS template uses
// a plain ASCII hyphen: a "•" is one cp1252 byte and extracts cleanly, but the hyphen cannot be
// mangled by any encoding an unknown portal decides to read the text layer as.
func (d *doc) bulletAs(mark, s string, size float64) {
	d.pdf.SetX(d.x)
	d.pdf.SetFont("Helvetica", "", size)
	d.pdf.CellFormat(3.2, lead, d.tr(mark), "", 0, "L", false, 0, "")
	d.pdf.SetLeftMargin(d.x + 3.2)
	d.pdf.MultiCell(d.w-3.2, lead, d.tr(s), "", "L", false)
	d.pdf.SetLeftMargin(d.x)
	d.pdf.SetX(d.x)
}

func (d *doc) image(name string, data []byte, x, y, w, h float64) {
	d.pdf.RegisterImageOptionsReader(name, fpdf.ImageOptions{ImageType: "JPEG"}, bytes.NewReader(data))
	d.pdf.ImageOptions(name, x, y, w, h, false, fpdf.ImageOptions{ImageType: "JPEG"}, 0, "")
}

// ---------- keeping a short section off a page it would only partly fit on ----------
//
// SetAutoPageBreak only knows "this cell would cross the bottom margin", not "this heading
// is about to be stranded with two bullets under it". A short list section (contact,
// languages, activities, skills, certificates) is small enough to treat as one atomic block:
// measure it before drawing, and if it will not fit in what is left of the page, break the
// page first so the whole section, heading included, starts fresh. Work experience and
// education are long by nature and are never wrapped in this: splitting them across pages is
// normal and expected.
const (
	mainHeadH = 9.2 // mainSection: Ln(2.6) + 5mm heading + Ln(1.6)
	railHeadH = 8.0 // railSection: Ln(3) + 4.4mm heading + Ln(0.6)
)

// fits reports whether h more millimetres can be drawn below the current Y without crossing
// the bottom margin.
func (d *doc) fits(h float64) bool {
	_, ph := d.pdf.GetPageSize()
	_, _, _, bm := d.pdf.GetMargins()
	return d.pdf.GetY()+h <= ph-bm
}

// keepTogether forces a page break before drawing anything if a block of height h would not
// fit entirely below the current Y.
func (d *doc) keepTogether(h float64) {
	if !d.fits(h) {
		d.pdf.AddPage()
	}
}

// keepTogetherOn is keepTogether with the page-break itself supplied by the caller, for
// drawRail's second pass, where "the next page" is not always a fresh AddPage: it may be a
// page the main column already created.
func (d *doc) keepTogetherOn(h float64, advance func()) {
	if !d.fits(h) {
		advance()
	}
}

// wrapLines returns how many lines s will occupy at width w using the current font, so a
// section's real printed height can be measured with the same wrapping fpdf itself would use,
// rather than assuming every item is one line.
func (d *doc) wrapLines(s string, w float64) int {
	if s == "" {
		return 0
	}
	n := len(d.pdf.SplitLines([]byte(d.tr(s)), w))
	if n == 0 {
		n = 1
	}
	return n
}

// sectionHeight adds a heading height to the wrapped height of every item in a short list
// section, so keepTogether can be told up front whether the whole thing fits.
func (d *doc) sectionHeight(headH, fontSize, indent float64, items []string) float64 {
	d.pdf.SetFont("Helvetica", "", fontSize)
	h := headH
	for _, s := range items {
		h += float64(d.wrapLines(s, d.w-indent)) * lead
	}
	return h
}

// wrapContact splits a contact line into pieces that each fit within w at the current font.
// Shortening (contactLinks) is the first line of defence against a rail this narrow; this is
// the guarantee behind it: no string, however long, can
// still run out of its column. It prefers to break right after a '/' or '-' when the fitting
// prefix contains one, so a wrapped URL still reads as two sensible fragments
// ("linkedin.com/in/first-" then "last-5287a1b2") rather than a break with no visual cue at
// all, a space when the line is ordinary prose, and a hard character split when there is
// none of the three, so nothing this returns can still overflow no matter how the string is
// shaped. Without the space the fallback broke plain text mid-word: a long city and country
// line came out as "Hollowbrook Heights, The Northern Terri" and "tories".
func (d *doc) wrapContact(s string, w float64) []string {
	s = d.tr(s)
	if d.pdf.GetStringWidth(s) <= w {
		return []string{s}
	}
	var out []string
	r := []rune(s)
	start, lastSep := 0, -1
	for i := 0; i < len(r); i++ {
		// The separator is only recorded once it is confirmed to sit inside a prefix that
		// still fits; checked before this, an overflow-causing '/' or '-' would otherwise
		// mark itself as a safe break point and end up included in the piece it just
		// overflowed (TestContactLineNeverExceedsRail caught exactly this by a fraction of
		// a millimetre).
		if d.pdf.GetStringWidth(string(r[start:i+1])) > w {
			cut := i
			if lastSep > start {
				cut = lastSep + 1
			}
			if cut <= start {
				cut = start + 1 // always make progress, even for one absurdly wide rune
			}
			out = append(out, strings.TrimRight(string(r[start:cut]), " "))
			for cut < len(r) && r[cut] == ' ' {
				cut++ // a break at a space leaves it behind rather than indenting the next line
			}
			start, lastSep = cut, -1
			i = cut - 1
			continue
		}
		if r[i] == '/' || r[i] == '-' || r[i] == ' ' {
			lastSep = i
		}
	}
	out = append(out, string(r[start:]))
	return out
}

// contactHeight is sectionHeight for the contact block specifically: wrapContact's slash/dash
// aware wrap is what railContact and sglContact actually draw, not sectionHeight's plain word
// wrap, so the height reserved by keepTogetherOn must come from the same function the drawing
// uses or the two can silently disagree about how many lines a long URL takes.
func (d *doc) contactHeight(headH, fontSize float64, links []contactLine) float64 {
	d.pdf.SetFont("Helvetica", "", fontSize)
	h := headH
	for _, c := range links {
		h += float64(len(d.wrapContact(c.text, d.w))) * lead
	}
	return h
}

// minLead is how many items must fit alongside a heading for keepTogether to leave the
// section where it is. Two was tried first and immediately reproduced the exact defect this
// exists to avoid, just moved: a heading landing at the foot of a page with two items under
// it and the other ten continuing on the next page with no heading at all still reads as
// broken, it is just a smaller break than moving the whole thing. Five is enough to look
// like a deliberate block of content rather than a stub, for either a one-line skill/language
// or a two-line certificate. Below five, the section moves to the next page in full instead
// Repeating the heading on the next page was the other option and was rejected: no other
// section here — work experience, education — ever repeats its heading across a page break.
const minLead = 5

// leadHeight is sectionHeight capped to the heading plus the first `lead` items rather than
// every item in the list. keepTogether only needs to know whether a heading and a first
// minLead items fit, not whether the entire list does: a list drawn one item at a time
// (bullet or body per entry, the pattern every caller of this uses) already continues onto
// a fresh page mid-list on its own, the same "normal and expected" way work experience and
// education always have, because auto page break is still on while the main column is
// drawn. Measuring the full section height here instead moved a whole 12-item skills list
// to the next page even when ten of them would have fit, leaving the bottom of the previous
// page blank for no reason. A multi-column grid (render_single.go's skills layout) is not
// this: splitting a grid mid-row scrambles it, so that one keeps measuring its full height.
func (d *doc) leadHeight(headH, fontSize, indent float64, items []string, lead int) float64 {
	if lead > len(items) {
		lead = len(items)
	}
	return d.sectionHeight(headH, fontSize, indent, items[:lead])
}

// drawRail draws the double column template's rail after the entire main
// column, across however many pages that needed — but starting the rail's own content on
// PAGE 1, not on whichever page the main column's cursor happened to end on.
//
// A resume may run to two pages, and that is fine, but an empty grey panel on page 1 with the
// name, contact and every short list shoved onto page 2 is a worse defect than the weaker
// guarantee this leaves in its place. So the whole main column is drawn first, then this comes
// back for the rail:
//
//   - It paints the rail's background on EVERY page the document runs to, colour only, with
//     or without rail text on it: a page 2 with the main column still indented 65mm and
//     nothing to its left reads as a loose
//     sheet, and the panel is what says it belongs to the page before it. The panels for
//     pages the rail never reached are painted last, after all the text — safe only because
//     the main column never draws inside the rail's width, and skipped on any page that
//     already has rail text, where a fill over the top would hide it.
//   - It draws rail content starting on page 1, moving to page 2 (or a later existing
//     page) only when a section, measured in advance, will not fit what remains of the
//     current one — reusing a page the main column already made rather than inventing a
//     new one, for as long as one is available, and repainting the panel there as it goes.
//     Only once rail content has run past every page the main column touched does it fall
//     back to creating a fresh page.
//   - Auto page break is switched off for the duration: fpdf's own automatic break always
//     appends a brand-new page at the end of the document, which would skip straight past
//     any main-column page still waiting to receive rail text. draw must therefore guard
//     every section that could plausibly overflow a page with keepTogetherOn(height,
//     advance), the same way keepTogether already guards the main column's short sections.
//
// What this keeps, and what it trades: on any single page, that page's main-column text is
// written to the content stream before that page's rail text — the rail is only ever
// appended to a page after the whole main-column pass across every page is done, never
// interleaved live, so this cannot happen out of order. The main column's own draw order is
// untouched and stays unbroken across however many pages it spans. What no longer holds is
// the document-wide version of that invariant: a raw content-stream extractor
// reading straight through the file now sees page 1's rail text before page 2's
// main-column text, because each page's own bytes (main, then rail) come out in page
// order. TestMainPrecedesRailPerPage asserts the guarantee actually being kept in place of
// the retired TestDrawOrderInvariantAcrossPages; TestDrawOrderInvariant and
// TestNameIsOneTextRun are untouched, and `single` (render_single.go) remains the template
// for anyone who needs the single, uninterrupted reading order this template no longer
// promises across a page break, because the rail now starts on page 1.
//
// x, w: the rail's column geometry. topY: where its content starts on page 1, below
// whatever page-1-only furniture (a photo, a name) the caller already drew there. contY:
// where it restarts on any later page. paintPanel repaints the rail's background on a given
// page number.
func (d *doc) drawRail(x, w, topY, contY float64, paintPanel func(pageNo int), draw func(advance func())) {
	p := d.pdf
	mainPages := p.PageNo()
	p.SetPage(1)
	d.col(x, w)
	p.SetY(topY)

	// Page 1's panel is drawn by the caller, before any text, as page-1 furniture.
	painted := map[int]bool{1: true}

	p.SetAutoPageBreak(false, mB)
	defer p.SetAutoPageBreak(true, mB)

	draw(func() {
		if cur := p.PageNo(); cur < mainPages {
			p.SetPage(cur + 1)
		} else {
			p.AddPage()
		}
		paintPanel(p.PageNo())
		painted[p.PageNo()] = true
		d.col(x, w)
		p.SetY(contY)
	})

	// Every remaining page gets the panel as colour alone. Last, because these pages already
	// carry their main-column text and a fill is opaque; harmless because that text starts
	// well to the right of the rail.
	last := max(p.PageNo(), mainPages)
	for n := 1; n <= last; n++ {
		if painted[n] {
			continue
		}
		p.SetPage(n)
		paintPanel(n)
	}

	// fpdf's own page count, at output time, is however many pages SetPage last landed on
	// (its putpages() reads the *current* page pointer, not len(pages)), and that is
	// exactly why this needs to go back for the rail rather than just leaving the cursor
	// where the main column stopped: whenever the rail finishes on an EARLIER page than
	// the main column's last one (typically page 1, because the rail was short enough to
	// fit there), the pointer must be pushed forward again or every page after it — main
	// column included — silently never makes it into the output file at all.
	if p.PageNo() < mainPages {
		p.SetPage(mainPages)
	}
}
