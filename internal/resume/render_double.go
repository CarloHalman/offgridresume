package resume

import "github.com/go-pdf/fpdf"

// ---------- Two column, best looking ----------
//
// The one that looks best on a desk. It is allowed to spend more on the eye
// than the other two, and it spends it on: a rail tinted with the accent instead of a
// neutral grey, a circular photo with an accent ring when the version asks for one, headings
// marked with a short accent rule, and the name set in Times against Helvetica everywhere
// else — one paired serif, for the name only, which is the one place the sources allow a
// second face.
//
// What it is not allowed to spend: nothing an ATS must extract on its own may live in the
// rail. Job titles, employers, dates, programmes and institutions all stay in the main
// column; the rail carries contact details, skills, languages and activities, which is
// exactly the split the research recommends for a two column layout (§1 and §6 there). The
// profile sits at the top of the MAIN column rather than in the rail, because it is the block
// a 7-second skim is guaranteed to reach and 8.4pt in a 47mm rail is not where it belongs.
//
// Geometry: rail 59mm, 6mm inner margin and 6mm from the rail edge to the main
// column so the two gaps match, photo 40mm at 68% of the rail width.
const (
	railW   = 59.0
	railPad = 6.0
	photoR  = 20.0
	photoY  = 28.0
	railTxt = 8.6 // rail body: small, but above the 9.0pt floor only the main column must hold
	// nameFloor is the smallest the name is set at to fit its column. A name that still does not
	// fit wraps at this size.
	nameFloor = 15.0
)

// railPanel paints the rail's background: the accent at 8%, not a neutral grey, so the panel
// belongs to the colour already on the page. A plain rectangle since 0.19.0:
// the 14mm rounded right corners were softening the one straight edge the layout has, and a
// hard vertical line down the page is what separates the two columns. Broken out because
// every page the resume runs to carries it, text on it or not: see drawRail in render.go.
func railPanel(p *fpdf.Fpdf) {
	t := wash(accent, 0.08)
	p.SetFillColor(t[0], t[1], t[2])
	p.Rect(0, 0, railW, 297, "F")
}

// ptToMM is a type size in points as the millimetres fpdf measures a text run in.
func ptToMM(pt float64) float64 { return pt * 25.4 / 72 }

func drawDouble(d *doc, resume *ResumeData) {
	p := d.pdf
	t := resume.word

	// The tinted rail is filled first because it is a background; the TEXT order is what
	// matters and that is enforced further down.
	railPanel(p)

	const cx = railW / 2
	if resume.showPhoto() {
		p.ClipCircle(cx, photoY, photoR, false)
		d.image("photo", resume.Photo, cx-photoR, photoY-photoR, 2*photoR, 2*photoR)
		p.ClipEnd()
		p.SetDrawColor(accent[0], accent[1], accent[2])
		p.SetLineWidth(0.5)
		p.Circle(cx, photoY, photoR, "D")
	}

	// Name and headline are one block, vertically centred on the photo, so the two relate
	// to each other instead of sitting at heights that have nothing to do with one another.
	d.col(railW+railPad, 210-railW-railPad-mR)
	// The headline wraps rather than running out of the column, so its height has to be
	// measured before the block is placed. Drawn at a fixed one line, a long headline printed
	// past the right margin and was clipped mid-word.
	headlineLines := 0
	if resume.Headline != "" {
		p.SetFont("Helvetica", "", 10)
		headlineLines = max(1, len(p.SplitLines([]byte(d.tr(resume.Headline)), d.w)))
	}
	// The name shrinks, down to nameFloor, until it fits the column; see fitName.
	nameSize, nameLines := d.fitName(resume.Name, "Times", "", 23, nameFloor, d.w)
	blockH := nameSize*0.42*float64(len(nameLines)) + 5*float64(headlineLines)
	// With a photo the name block is centred on it and the rail starts below it: the photo
	// fills the top of the rail, so the Contact heading cannot sit beside the name and goes
	// under the photo instead. With the photo switched off the name block moves to the top
	// margin, so the 40mm the photo occupied comes back as content rather than as white space,
	// and the rail starts at the name's own height: the Contact heading's baseline sits on the
	// baseline of the name.
	nameY, railTop := photoY-blockH/2, photoY+photoR+railPad
	if !resume.showPhoto() {
		nameY = mT
		nameBase := nameY + nameSize*0.42/2 + 0.3*ptToMM(nameSize)
		railTop = nameBase - (3 + 4.4/2 + 0.3*ptToMM(9)) // railSection: Ln(3), a 4.4mm cell in 9pt
	}
	p.SetY(nameY)
	d.rgb(ink)
	d.name(nameLines, nameSize)
	if resume.Headline != "" {
		d.rgb(accent)
		p.SetFont("Helvetica", "", 10)
		p.SetX(d.x)
		p.MultiCell(d.w, 5, d.tr(resume.Headline), "", "L", false)
		d.rgb(ink)
	}

	// ---- INVARIANT: the entire main column is drawn, code-order, BEFORE the rail. ----
	// pdftotext -raw and Apache PDFBox (so Tika, so most Java ATS pipelines) read in
	// content-stream order, not by position. Drawing the main column first is what makes
	// the extracted text come out as a normal resume with each job title next to its dates.
	// Swapping these two blocks silently destroys machine readability and looks identical
	// on screen. render_test.go asserts it.
	//
	// This still holds page by page once the rail is drawn (below): on any single page,
	// its main-column text is written before its rail text. It no longer holds across the
	// whole document when the main column spills, because the rail is placed starting on
	// page 1, not on whichever page the main column's cursor ended on. See
	// render.go:drawRail for why, and what it trades away.
	// One section, licences then certificates: they are the same kind of fact to whoever is
	// checking, and they are parsed-critical, so they stay in the main column and never go in
	// the rail. Each is one line with its year or expiry right aligned, matching the education
	// entries rather than hanging on a line of its own. Drawn where the order puts it among
	// the main column's sections.
	drawCreds := func() {
		creds := credentials(resume)
		if len(creds) == 0 {
			return
		}
		d.keepTogether(mainHeadH + float64(min(minLead, len(creds)))*(4.3+0.8))
		d.mainSection(t("credentials"))
		for _, c := range creds {
			d.certLine(c)
		}
	}

	if resume.Profile != "" {
		d.mainSection(t("profile"))
		d.body(resume.Profile, 9.6)
	}
	// The order decides the sequence within each column; no section changes column.
	for _, key := range resume.sections() {
		switch key {
		case "experiences":
			d.mainEntries(t("work"), resume.Jobs)
		case "education":
			d.mainEntries(t("education"), resume.Schools)
		case "licences":
			drawCreds()
		}
	}

	// ---- rail content, drawn only now, but starting on PAGE 1 ----
	// See render.go:drawRail for what this trades and why: the rail stays visible
	// from page 1 even when the main column spills onto a second, which the strict
	// document-wide "main column entirely, then the rail" reading cannot give
	// without leaving page 1 an empty panel. Every section below is measured before it is
	// drawn (keepTogetherOn, not keepTogether) so a spill moves to the next page drawRail
	// hands out rather than falling through fpdf's own auto page break, which would jump
	// straight to a brand new page at the end of the document.
	d.drawRail(railPad, railW-2*railPad, railTop, mT,
		func(int) { railPanel(p) },
		func(advance func()) {
			if links := contactLinks(resume); len(links) > 0 {
				d.keepTogetherOn(d.contactHeight(railHeadH, railTxt, links), advance)
				d.railSection(t("contact"))
				d.railContact(resume)
			}
			// Skills, languages and activities are the three sections it is safe to put in
			// a rail: an ATS that drops the rail entirely still has a complete work history,
			// and no skill loses the employer and dates it was attributed to, because it
			// never had any. Everything else stayed in the main column above.
			for _, key := range resume.sections() {
				switch key {
				case "skills":
					d.railList(t("skills"), resume.Skills, advance)
				case "languages":
					d.railList(t("languages"), resume.Langs, advance)
				case "activities":
					d.railActivities(t("activities"), resume.Activities, advance)
				}
			}
		})
}

// mainEntries is the work or the education section of the main column.
func (d *doc) mainEntries(head string, entries []Job) {
	if len(entries) == 0 {
		return
	}
	d.mainSection(head)
	for _, j := range entries {
		d.entry(j)
	}
}

// railList is one short list in the rail, kept on one page.
func (d *doc) railList(head string, items []string, advance func()) {
	if len(items) == 0 {
		return
	}
	d.keepTogetherOn(d.sectionHeight(railHeadH, railTxt, 0, items), advance)
	d.railSection(head)
	for _, item := range items {
		d.body(item, railTxt)
		d.noteUnfit(item)
	}
}

// railActivities is the activities section in the rail. A plain activity is one line, as the
// other rail lists are; one with a role, an organisation or dates stacks them, because the
// rail has no room for a date column. The whole section is measured first, the way railList
// measures its items.
func (d *doc) railActivities(head string, acts []Activity, advance func()) {
	if len(acts) == 0 {
		return
	}
	d.keepTogetherOn(railHeadH+d.railActivityItems(acts, false), advance)
	d.railSection(head)
	d.railActivityItems(acts, true)
}

// railActivityItems draws the activities, or with draw false only measures them, so the
// height kept together is the height drawn.
func (d *doc) railActivityItems(acts []Activity, draw bool) float64 {
	p := d.pdf
	h := 0.0
	line := func(s, style string, size float64, c [3]int) {
		if s == "" {
			return
		}
		p.SetFont("Helvetica", style, size)
		h += float64(d.wrapLines(s, d.w)) * lead
		if draw {
			d.rgb(c)
			p.SetX(d.x)
			p.MultiCell(d.w, lead, d.tr(s), "", "L", false)
			d.rgb(ink)
		}
	}
	for i, a := range acts {
		if i > 0 && (!a.plain() || !acts[i-1].plain()) {
			h += 1.4
			if draw {
				p.Ln(1.4)
			}
		}
		if a.plain() {
			line(activityItem(a), "", railTxt, ink)
			if draw {
				d.noteUnfit(a.Title)
			}
			continue
		}
		j := activityJob(a)
		line(j.Role, "B", railTxt, ink)
		line(j.Org, "", railTxt-0.6, muted)
		line(j.Dates, "", railTxt-0.6, muted)
		line(j.Body, "", railTxt, ink)
		if draw {
			d.noteUnfit(joinNonEmpty(", ", j.Role, j.Org, a.Title))
		}
	}
	return h
}
