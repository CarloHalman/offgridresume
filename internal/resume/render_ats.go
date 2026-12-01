package resume

// ---------- Plain ATS ----------
//
// One job: survive a parser. Everything else, including how it looks, is secondary. This is
// the one to send into a portal that runs its own extractor rather than showing a human the
// PDF. What actually breaks ATS parsing: columns, tables, text boxes, headers and footers,
// icons, invented headings.
//
// What that means here, and why each one is not just taste:
//
//   - Single column, left aligned, one reading order. No rail, so nothing can interleave.
//   - No colour at all. The accent is deliberately ignored, not muted: colour is decoration
//     everywhere on this page and there is no decoration on this page.
//   - No rules, no panels, no photo EVER. It ignores resume.ShowPhoto rather than honouring it,
//     because an image is dead weight to a parser and a liability in the countries that read
//     it (EEOC in the US, the Equality Act 2010 in the UK).
//   - The literal headings a keyword search looks for ("Summary", "Skills", "Certifications",
//     and the "Contact" over the contact lines), not the friendlier ones the other two
//     templates use. words.go:atsWord.
//   - Nothing depends on horizontal position. A role, its employer and its dates are three
//     plain lines, so a parser that sorts by position and one that reads the content stream
//     both get the same three facts in the same order.
//   - Nothing below 10pt, and nothing in a header or footer, which parsers routinely skip.
const (
	atsX = 20.0          // inside the 1 inch standard margin, well above the 0.5 inch floor
	atsW = 210 - 2*atsX  // 170mm of text
	atsB = 10.0          // body size; the floor for this template, not just for the page
	atsH = 3.4 + 5.4 + 1 // atsSection's own height, for keepTogether
)

func drawATS(d *doc, resume *ResumeData) {
	p := d.pdf
	t := resume.atsWord
	d.col(atsX, atsW)
	p.SetY(mT + 4)
	d.rgb(ink)

	// The name as ONE text run, then the headline, and the profile summary under them. The
	// contact facts follow under a Contact heading, each on a line of its own: no separator for
	// a parser to have to split on, and no reliance on a header. An own field is one line too,
	// so a free text such as a label with its address stays whole.
	// A name too wide for the line is set smaller until it fits, still one text run; see fitName.
	nameSize, nameLines := d.fitName(resume.Name, "Helvetica", "B", 16, 12, d.w)
	p.SetFont("Helvetica", "B", nameSize)
	for _, line := range nameLines {
		p.SetX(d.x)
		p.CellFormat(d.w, 7*nameSize/16, string(line), "", 1, "L", false, 0, "")
	}
	if resume.Headline != "" {
		p.SetFont("Helvetica", "", 11)
		p.SetX(d.x)
		p.MultiCell(d.w, 5.2, d.tr(resume.Headline), "", "L", false)
	}
	drawContact := func() {
		links := contactLinks(resume)
		if len(links) == 0 {
			return
		}
		p.SetFont("Helvetica", "", atsB)
		h := atsH
		for _, c := range links {
			h += float64(len(d.wrapContact(c.text, d.w))) * 4.6
		}
		d.keepTogether(h)
		d.atsSection(t("contact"))
		p.SetFont("Helvetica", "", atsB)
		for _, c := range links {
			for _, line := range d.wrapContact(c.text, d.w) {
				p.SetX(d.x)
				p.CellFormat(d.w, 4.6, line, "", 1, "L", false, 0, c.href)
			}
		}
	}

	// The credential block goes where the order puts it. First, it sits straight under the
	// summary: a portal that filters on a registration number reads top down like everyone
	// else. In its usual place it comes after education, still above skills.
	drawCreds := func() {
		creds := credentials(resume)
		if len(creds) == 0 {
			return
		}
		d.keepTogether(d.leadHeight(atsH, atsB, 0, creds, minLead))
		d.atsSection(t("credentials"))
		for _, c := range creds {
			d.body(c, atsB)
		}
	}

	if resume.Profile != "" {
		d.atsSection(t("profile"))
		d.body(resume.Profile, atsB)
	}
	drawContact()
	// The short lists are one plain line per item: a comma-joined run would extract as one
	// string and a parser scoring "years with X" cannot attribute anything to it.
	list := func(head string, items []string) {
		if len(items) == 0 {
			return
		}
		// A heading stranded at the foot of a page is not a parsing problem, but it costs one
		// line to avoid and this is the same guard the other two templates use.
		d.keepTogether(d.leadHeight(atsH, atsB, 0, items, minLead))
		d.atsSection(head)
		for _, item := range items {
			d.body(item, atsB)
		}
	}
	for _, key := range resume.sections() {
		switch key {
		case "experiences":
			d.atsEntries(t("work"), resume.Jobs)
		case "education":
			d.atsEntries(t("education"), resume.Schools)
		case "licences":
			drawCreds()
		case "skills":
			list(t("skills"), resume.Skills)
		case "languages":
			list(t("languages"), resume.Langs)
		case "activities":
			d.atsActivities(t("activities"), resume.Activities, list)
		}
	}
}

// atsEntries is the work or the education section.
func (d *doc) atsEntries(head string, entries []Job) {
	if len(entries) == 0 {
		return
	}
	d.atsSection(head)
	for _, j := range entries {
		d.atsEntry(j)
	}
}

// atsActivities prints plain activities as the plain lines they always were, and one with a
// role, an organisation or dates the way a job prints.
func (d *doc) atsActivities(head string, acts []Activity, list func(string, []string)) {
	var plain []string
	for _, a := range acts {
		if a.plain() {
			plain = append(plain, activityItem(a))
		}
	}
	if len(plain) == len(acts) {
		list(head, plain)
		return
	}
	d.keepTogether(atsH + 3*4.6)
	d.atsSection(head)
	for _, a := range acts {
		if a.plain() {
			d.body(activityItem(a), atsB)
			continue
		}
		d.atsEntry(activityJob(a))
	}
}

// atsSection is a bold heading and nothing else: no rule, no colour, no indent.
func (d *doc) atsSection(title string) {
	d.pdf.Ln(3.4)
	d.rgb(ink)
	d.pdf.SetFont("Helvetica", "B", 11.5)
	d.pdf.SetX(d.x)
	d.pdf.CellFormat(d.w, 5.4, d.tr(title), "", 1, "L", false, 0, "")
	d.pdf.Ln(1)
}

// atsEntry stacks role, employer and dates on three plain lines instead of pairing the role
// with right-aligned dates the way doc.entry does. doc.entry's pairing is safe for a
// stream-order extractor and looks better, which is why the other two templates keep it;
// this one gives up the look so that nothing at all depends on where a cell sits across the
// page. Bullets take an ASCII hyphen rather than "•" for the same reason.
func (d *doc) atsEntry(j Job) {
	p := d.pdf
	p.SetFont("Helvetica", "B", 10.5)
	p.SetX(d.x)
	p.MultiCell(d.w, 4.8, d.tr(j.Role), "", "L", false)
	sub := j.Org
	if j.Place != "" {
		sub += ", " + j.Place
	}
	p.SetFont("Helvetica", "", atsB)
	if sub != "" {
		p.SetX(d.x)
		p.MultiCell(d.w, 4.4, d.tr(sub), "", "L", false)
	}
	if j.Dates != "" {
		p.SetX(d.x)
		p.CellFormat(d.w, 4.4, d.tr(j.Dates), "", 1, "L", false, 0, "")
	}
	d.entryText(j, atsB, "-")
	p.Ln(1.8)
}
