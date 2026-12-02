package resume

import (
	"sort"
	"strings"
)

// ---------- Single column, human first ----------
//
// One reading order, so it is still safe to send through an ATS, but laid out for a person
// rather than for a parser: the plain ATS template (render_ats.go) now covers the portal you
// do not trust, which frees this one to spend on hierarchy and air.
//
// What it spends it on: a centred name in the accent over a headline set large enough to
// actually be read, one contact block under it, a rule, then section headings a size up from
// the two column template's with a hairline accent rule under each, and enough space between
// blocks that the eye finds the next heading without hunting. The profile sits directly under
// the rule because that top block is the only part a 7-second skim is guaranteed to reach
// (TheLadders, 2018).
//
// Nothing is uppercased and nothing is letter-spaced: fpdf has no tracking, so tracking would
// mean one text run per character and that is exactly what destroys machine readability
// The weight comes from bold, size and the rules instead.

const (
	sglX = 18.0  // left margin
	sglW = 174.0 // text width, so the right margin matches

	sglPhotoD = 30.0 // photo diameter, top left when the version asks for one
	sglPhotoG = 5.0  // gap from the photo to the header block beside it
	sglPhotoR = 8.0  // slack kept on the right, so the centred header sits nearer the photo

	sglHead  = 11.0                  // section heading, a step up from the two column template
	sglBody  = 10.0                  // body: the whole point of this template is that it reads
	sglHeadH = mainHeadH + 2.4 + 1.2 // sglSection: Ln(2.4) + mainSection + Ln(1.2)
	sglCertH = 4.3 + 0.8             // sglCert: one line plus the gap after it

	sglListCols = 3   // skills and languages
	sglCertCols = 2   // licences and certificates, whose items are longer
	sglColGap   = 4.0 // space kept right of a column, as in doc.columns
)

func drawSingle(d *doc, resume *ResumeData) {
	p := d.pdf
	t := resume.word

	// The header is the one place this template is two columns wide: with a photo, a circle
	// sits top left and the name, headline and contact block move right of it. Everything
	// below the rule, and the whole text layer, is still a single column in one reading
	// order — an image carries no text, so what a parser sees is unchanged. Without a photo
	// the header takes the full width back and is centred, exactly as before.
	top := 18.0
	headX, headW := sglX, sglW
	if resume.showPhoto() {
		top = mT + 2
		cx, cy := sglX+sglPhotoD/2, top+sglPhotoD/2
		p.ClipCircle(cx, cy, sglPhotoD/2, false)
		d.image("photo", resume.Photo, sglX, top, sglPhotoD, sglPhotoD)
		p.ClipEnd()
		p.SetDrawColor(accent[0], accent[1], accent[2])
		p.SetLineWidth(0.5)
		p.Circle(cx, cy, sglPhotoD/2, "D")
		// The header centres in what is left of the width, so widening that box pushes the
		// text away from the photo. 9mm of gap plus the full remaining width left the name
		// stranded in the middle of the page with a hole beside the picture; a smaller gap
		// and a few millimetres of unused slack on the right pull the whole block back
		// towards it without left-aligning it, which would lose the centred header this
		// template is built around.
		headX = sglX + sglPhotoD + sglPhotoG
		headW = sglX + sglW - headX - sglPhotoR
	}
	d.col(headX, headW)
	p.SetY(top)

	d.sglCentred(resume.Name, "B", 23, accent, 10.4, "")
	// The headline was 11pt grey and read as a caption under the name. It is the one line
	// that says what this person is, so it is set in ink, a size up, with air around it.
	d.sglCentred(resume.Headline, "", 12, ink, 6.4, "")
	p.Ln(2.2)
	d.sglContact(resume)

	// Back to the full width, below whichever of the two is deeper: a short header must not
	// let the rule cut through the photo.
	d.col(sglX, sglW)
	if resume.showPhoto() {
		if bottom := top + sglPhotoD; p.GetY() < bottom {
			p.SetY(bottom)
		}
	}
	p.Ln(2.0)
	p.SetDrawColor(accent[0], accent[1], accent[2])
	p.SetLineWidth(0.5)
	y := p.GetY()
	p.Line(d.x, y, d.x+d.w, y)
	p.Ln(2.6)

	// The credential block is drawn where the order puts it: right under the profile for a
	// hospital, a building site or a courtroom, which screen on it before anything else, or in
	// its usual place above skills.
	drawCreds := func() {
		creds := credentials(resume)
		if len(creds) == 0 {
			return
		}
		// Two columns, filled column by column like the skills grid, so one short credential
		// no longer takes a whole line. A grid cannot be split across a page without
		// scrambling it, so the guard measures all of it (sglCertGridH).
		d.keepTogether(sglHeadH + d.sglCertGridH(creds, sglCertCols))
		d.sglSection(t("credentials"))
		d.columns(creds, sglCertCols, d.sglCert)
	}

	if resume.Profile != "" {
		d.sglSection(t("profile"))
		d.body(resume.Profile, sglBody)
	}
	for _, key := range resume.sections() {
		switch key {
		case "experiences":
			d.sglEntries(t("work"), resume.Jobs)
		case "education":
			d.sglEntries(t("education"), resume.Schools)
		case "licences":
			drawCreds()
		case "skills":
			d.sglBulletGrid(t("skills"), resume.Skills)
		case "languages":
			d.sglBulletGrid(t("languages"), resume.Langs)
		case "activities":
			d.sglActivities(t("activities"), resume.Activities)
		}
	}
}

// sglBulletGrid is a short list of short items in three columns. A dozen skills in one column
// ran the whole way down the page and left most of its width empty; three columns hold the
// same list in a quarter of the height. The fill order is column by column, top to bottom, so
// the extracted text keeps the stored order instead of scrambling across columns. A grid
// split by a page break would scramble it, so the guard measures all of it.
func (d *doc) sglBulletGrid(head string, items []string) {
	if len(items) == 0 {
		return
	}
	rows := (len(items) + sglListCols - 1) / sglListCols
	d.keepTogether(sglHeadH + float64(rows)*lead)
	d.sglSection(head)
	d.bulletColumns(items, sglListCols)
}

// sglCertGridH is the height of the credentials laid out by doc.columns in cols columns: the
// taller of the columns, each item measured at the width it wraps inside, so a long name that
// takes two lines is counted.
func (d *doc) sglCertGridH(creds []string, cols int) float64 {
	rows := (len(creds) + cols - 1) / cols
	w := d.w/float64(cols) - sglColGap
	tallest := 0.0
	for c := 0; c*rows < len(creds); c++ {
		h := 0.0
		for _, s := range creds[c*rows : min((c+1)*rows, len(creds))] {
			h += d.certHeight(s, w)
		}
		tallest = max(tallest, h)
	}
	return tallest
}

// sglEntries is the work or the education section.
func (d *doc) sglEntries(head string, entries []Job) {
	if len(entries) == 0 {
		return
	}
	d.sglSection(head)
	for _, j := range entries {
		d.entry(j)
	}
}

// sglList is a short list drawn one item at a time, so the guard only has to fit the heading
// and a first minLead items (render.go:leadHeight).
func (d *doc) sglList(head string, items []string) {
	if len(items) == 0 {
		return
	}
	d.keepTogether(d.leadHeight(sglHeadH, sglBody, 3.2, items, minLead))
	d.sglSection(head)
	for _, item := range items {
		d.bulletAs("•", item, sglBody)
	}
}

// sglActivities prints plain activities as the bullet list they always were, and one with a
// role, an organisation or dates the way a job prints, the dates in the same column.
func (d *doc) sglActivities(head string, acts []Activity) {
	if len(acts) == 0 {
		return
	}
	var plain []string
	for _, a := range acts {
		if a.plain() {
			plain = append(plain, activityItem(a))
		}
	}
	if len(plain) == len(acts) {
		d.sglList(head, plain)
		return
	}
	d.keepTogether(sglHeadH + 4.5 + 4.1 + 2*lead)
	d.sglSection(head)
	for _, a := range acts {
		if a.plain() {
			d.bulletAs("•", activityItem(a), sglBody)
			continue
		}
		d.entry(activityJob(a))
	}
}

// bulletColumns lays a short list across a fixed number of columns instead of one long
// single-column list. Built for skills: short one- or two-word items that are very unlikely
// to wrap, so a plain row count is close enough to size the grid without reimplementing
// MultiCell's wrapping. Column by column, top to bottom, keeps the reading order the same as
// a single list would have had, whereas filling row by row would scramble it.
func (d *doc) bulletColumns(items []string, cols int) {
	d.columns(items, cols, func(s string) { d.bulletAs("•", s, sglBody) })
}

// sglSection is mainSection a size larger with more air around it: this template has no rail
// to break the page up, so both the hierarchy and the separation have to come from the type.
func (d *doc) sglSection(title string) {
	d.pdf.Ln(2.4)
	d.sectionHead(title, sglHead)
	d.pdf.Ln(1.2)
}

// sglCentred draws one centred line as a single text run. The cell is only as wide as the
// text, so a link's hotspot is the text and not the whole line.
func (d *doc) sglCentred(s, style string, size float64, c [3]int, h float64, href string) {
	if s == "" {
		return
	}
	d.pdf.SetFont("Helvetica", style, size)
	d.rgb(c)
	// Centred line by line. A string wider than the column used to be drawn as one cell wider
	// than the column, which put its tail past the right margin; wrapping first means each
	// piece is centred on the column it actually sits in.
	for _, line := range d.pdf.SplitLines([]byte(d.tr(s)), d.w) {
		w := d.pdf.GetStringWidth(string(line))
		d.pdf.SetX(d.x + max(0, (d.w-w)/2))
		d.pdf.CellFormat(w, h, string(line), "", 1, "C", false, 0, href)
	}
	d.rgb(ink)
}

// sglContact draws every contact fact as one wrapped, centred block in plain ink. Previously
// email/phone/city were small and grey on one line and the URLs were alone on a second,
// cramped and low contrast, and grey was doing the job of signalling "this is a link" with no
// text cue behind it. Colour must never carry that meaning by itself,
// and the visible text is always the full value regardless, so nothing is lost by setting it
// in the same high-contrast ink as the rest of the page. Each fact keeps its own cell and
// link annotation, wrapping onto as many centred lines as it takes.
func (d *doc) sglContact(resume *ResumeData) {
	links := contactLinks(resume)
	if len(links) == 0 {
		return
	}
	rank := func(c contactLine) int {
		switch {
		case strings.HasPrefix(c.href, "mailto:"):
			return 0
		case strings.HasPrefix(c.href, "tel:"):
			return 1
		}
		return 2
	}
	sort.SliceStable(links, func(i, j int) bool { return rank(links[i]) < rank(links[j]) })

	const sep = "   |   "
	d.pdf.SetFont("Helvetica", "", 9.5)
	d.rgb(ink)

	// Greedily wrap into lines that fit d.w, the way MultiCell would, but keeping each
	// fact as its own cell so its link annotation survives the wrap.
	var lines [][]contactLine
	var cur []contactLine
	curW := 0.0
	flush := func() {
		if len(cur) > 0 {
			lines = append(lines, cur)
			cur, curW = nil, 0
		}
	}
	for _, c := range links {
		pw := d.pdf.GetStringWidth(d.tr(c.text))
		if pw > d.w {
			// A single fact wider than the whole column: shortening (contactLinks) already
			// improved it, this is the guarantee behind that improvement. It gets its own
			// line(s) via wrapContact, never merged with a neighbour, so the "|" separator
			// used between different facts is never drawn between two fragments of the same
			// one, which would read as a break that isn't there.
			flush()
			for _, piece := range d.wrapContact(c.text, d.w) {
				lines = append(lines, []contactLine{{piece, c.href}})
			}
			continue
		}
		add := pw
		if len(cur) > 0 {
			add += d.pdf.GetStringWidth(sep)
		}
		if len(cur) > 0 && curW+add > d.w {
			flush()
			add = pw
		}
		cur = append(cur, c)
		curW += add
	}
	flush()

	for _, line := range lines {
		total := 0.0
		for i, c := range line {
			total += d.pdf.GetStringWidth(d.tr(c.text))
			if i < len(line)-1 {
				total += d.pdf.GetStringWidth(sep)
			}
		}
		d.pdf.SetX(d.x + max(0, (d.w-total)/2))
		for i, c := range line {
			text := c.text
			if i < len(line)-1 {
				text += sep
			}
			d.pdf.CellFormat(d.pdf.GetStringWidth(d.tr(text)), 4.6, d.tr(text), "", 0, "L", false, 0, c.href)
		}
		d.pdf.Ln(4.6)
	}
}

// sglCert splits "Name (2024)" into a bold name with the year right-aligned on the same
// line, the same pairing doc.entry uses for a role and its dates, instead of the name on one
// line and the year alone on the next. A certificate without a year is just the bold name;
// nothing here assumes the parenthesis is there.
func (d *doc) sglCert(s string) { d.certLine(s) }
