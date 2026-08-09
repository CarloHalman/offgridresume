package resume

// ---------- Plain ATS ----------
//
// One job: survive a parser. Everything else, including how it looks, is secondary. This is
// the one to send into a portal that runs its own extractor rather than showing a human the
// PDF (PLAN.md §10, and research/cv-layouts-by-sector.md §2 for what actually breaks ATS
// parsing: columns, tables, text boxes, headers and footers, icons, invented headings).
//
// What that means here, and why each one is not just taste:
//
//   - Single column, left aligned, one reading order. No rail, so nothing can interleave.
//   - No colour at all. The accent is deliberately ignored, not muted: colour is decoration
//     everywhere on this page and there is no decoration on this page.
//   - No rules, no panels, no photo EVER. It ignores resume.ShowPhoto rather than honouring it,
//     because an image is dead weight to a parser and a liability in the countries that read
//     it (EEOC in the US, the Equality Act 2010 in the UK).
//   - The literal headings a keyword search looks for ("Summary", "Skills", "Certifications"),
//     not the friendlier ones the other two templates use. words.go:atsWord.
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
	t := atsWord
	d.col(atsX, atsW)
	p.SetY(mT + 4)
	d.rgb(ink)

	// The name as ONE text run (PLAN.md §3, Finding 3), then every contact fact on a line of
	// its own: no separator for a parser to have to split on, and no reliance on a header.
	p.SetFont("Helvetica", "B", 16)
	p.SetX(d.x)
	p.CellFormat(d.w, 7, d.tr(resume.Name), "", 1, "L", false, 0, "")
	if resume.Headline != "" {
		p.SetFont("Helvetica", "", 11)
		p.SetX(d.x)
		p.CellFormat(d.w, 5.2, d.tr(resume.Headline), "", 1, "L", false, 0, "")
	}
	p.SetFont("Helvetica", "", atsB)
	for _, c := range contactLinks(resume) {
		for _, line := range d.wrapContact(c.text, d.w) {
			p.SetX(d.x)
			p.CellFormat(d.w, 4.6, line, "", 1, "L", false, 0, c.href)
		}
	}

	// Pinned, the credential block goes straight under the summary: a portal that filters on
	// a registration number reads top down like everyone else. Unpinned it stays in the list
	// below, still above skills.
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
	if resume.pinnedTop() {
		drawCreds()
	}
	if len(resume.Jobs) > 0 {
		d.atsSection(t("work"))
		for _, j := range resume.Jobs {
			d.atsEntry(j)
		}
	}
	if len(resume.Schools) > 0 {
		d.atsSection(t("education"))
		for _, s := range resume.Schools {
			d.atsEntry(s)
		}
	}
	// The short lists are one plain line per item: a comma-joined run would extract as one
	// string and a parser scoring "years with X" cannot attribute anything to it.
	//
	// Licences and certifications come BEFORE skills, which is the order the screen actually
	// runs in: a credential is a pass/fail filter (BIG registration, VCA, a bar admission)
	// and a skill is a ranking signal, so the thing that can disqualify the application
	// outright is the thing that goes higher up the page.
	if !resume.pinnedTop() {
		drawCreds()
	}
	for _, s := range []struct {
		head  string
		items []string
	}{
		{t("skills"), resume.Skills},
		{t("languages"), resume.Langs},
		{t("activities"), resume.Activities},
	} {
		if len(s.items) == 0 {
			continue
		}
		// A heading stranded at the foot of a page is not a parsing problem, but it costs one
		// line to avoid and this is the same guard the other two templates use.
		d.keepTogether(d.leadHeight(atsH, atsB, 0, s.items, minLead))
		d.atsSection(s.head)
		for _, item := range s.items {
			d.body(item, atsB)
		}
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
	for _, b := range j.Bullets {
		d.bulletAs("-", b, atsB)
	}
	p.Ln(1.8)
}
