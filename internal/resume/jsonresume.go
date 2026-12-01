package resume

import (
	"encoding/json"
	"strings"
)

// jsonResume emits the JSON Resume schema (jsonresume.org), the closest thing to a standard
// resume interchange format, embedded in the PDF as an attachment. An extractor that reads
// embedded files gets clean structured fields instead of guessing from layout. It is built
// from the same loaded rows as the visible page, so the two cannot drift.
func jsonResume(d *ResumeData) []byte {
	work := []map[string]any{}
	for _, j := range d.Jobs {
		w := map[string]any{"name": j.Org, "position": j.Role, "highlights": j.Bullets}
		putIf(w, "location", j.Place)
		putIf(w, "summary", j.Body)
		putIf(w, "startDate", j.Start)
		putIf(w, "endDate", j.End)
		work = append(work, w)
	}
	edu := []map[string]any{}
	for _, s := range d.Schools {
		e := map[string]any{"institution": s.Org, "studyType": s.Role}
		putIf(e, "startDate", s.Start)
		putIf(e, "endDate", s.End)
		// JSON Resume gives a study courses and no text, so the bullets of a study ride
		// there and its text has no place.
		if len(s.Bullets) > 0 {
			e["courses"] = s.Bullets
		}
		edu = append(edu, e)
	}
	skills := []map[string]any{}
	for _, r := range d.Skills {
		skills = append(skills, map[string]any{"name": r})
	}
	langs := []map[string]any{}
	for _, l := range d.Langs {
		name, level, _ := strings.Cut(strings.TrimSuffix(l, ")"), " (")
		langs = append(langs, map[string]any{"language": name, "fluency": level})
	}
	certs := []map[string]any{}
	for _, c := range d.Certs {
		name, year, _ := strings.Cut(strings.TrimSuffix(c, ")"), " (")
		certs = append(certs, map[string]any{"name": name, "date": year})
	}
	// JSON Resume has no licence field, and dropping them would lose the one thing a
	// regulated sector screens for first, so they ride in certificates with the issuer and
	// expiry kept in the name exactly as the page shows them.
	for _, l := range d.Licences {
		certs = append(certs, map[string]any{"name": l})
	}
	basics := map[string]any{
		"name": d.Name, "label": d.Headline, "phone": d.Phone, "email": d.Email,
		"summary": d.Profile,
		// the same facts the page shows: the structured copy must never carry more personal
		// data than the resume itself
		"location": location(d),
	}
	profiles := []map[string]any{}
	if d.LinkedIn != "" {
		profiles = append(profiles, map[string]any{"network": "LinkedIn", "url": urlOf(d.LinkedIn)})
	}
	if d.Website != "" {
		basics["url"] = urlOf(d.Website)
	}
	if len(profiles) > 0 {
		basics["profiles"] = profiles
	}
	// An activity with a role, an organisation or a date is volunteer work to JSON Resume,
	// which has a place for each of those. One with a title and text alone stays an interest.
	interests, volunteer := []map[string]any{}, []map[string]any{}
	for _, a := range d.Activities {
		if a.plain() {
			interests = append(interests, map[string]any{"name": activityLine(a.Title, a.Body)})
			continue
		}
		v := map[string]any{"position": a.Role}
		if a.Role == "" {
			v["position"] = a.Title
		}
		putIf(v, "organization", a.Org)
		putIf(v, "startDate", a.Start)
		putIf(v, "endDate", a.End)
		putIf(v, "summary", a.Body)
		volunteer = append(volunteer, v)
	}
	b, err := json.MarshalIndent(map[string]any{
		"$schema": "https://raw.githubusercontent.com/jsonresume/resume-schema/v1.0.0/schema.json",
		"basics":  basics, "work": work, "education": edu, "skills": skills,
		"languages": langs, "certificates": certs, "interests": interests,
		"volunteer": volunteer,
	}, "", "  ")
	if err != nil { // only reachable if a field holds an unmarshalable type
		return []byte("{}")
	}
	return b
}

// location is the address as the page prints it: street and postcode only when filled in.
func location(d *ResumeData) map[string]any {
	l := map[string]any{"city": d.City, "countryName": d.Country}
	putIf(l, "address", d.Street)
	putIf(l, "postalCode", d.Postcode)
	return l
}

func putIf(m map[string]any, k, v string) {
	if v != "" {
		m[k] = v
	}
}

// urlOf is the address as the printed link has it. A value that is not an address (no dot in
// the host) is kept as typed, so the embedded copy loses nothing.
func urlOf(s string) string {
	if h := webHref(s); h != "" {
		return h
	}
	return s
}
