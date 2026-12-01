#!/usr/bin/env python3
"""build.py - turn tools/fixtures/characters.md into storage documents.

    tools/fixtures/build.py            write the fixtures
    tools/fixtures/build.py -check     parse and report, write nothing

The markdown is the source of truth. Nobody hand-edits the JSON, because a fixture you cannot
regenerate is a fixture nobody dares change, and the assertions in render_test.go and
render_layout_test.go are written against what comes out of here.

Four documents are produced:

    static/demo.json                        Mara Castellanos, behind the "load the example" button
    internal/resume/testdata/fixture.json   the same Mara Castellanos document, one page of it
    internal/resume/testdata/bigfixture.json  Tobias Reinholt, long enough to overflow one
    internal/resume/testdata/dutchfixture.json  Noor Hendriks, a Dutch student, printed in Dutch

    The example and the one-page test fixture are deliberately the same document written
    twice, from one character sheet, so there is one sheet to keep honest instead of two that
    drift. The differences: the example also carries the sheet's "Example descriptions", so
    a visitor sees the Description field in use, and it leaves the website empty, while the
    test fixture and its golden pages stay as the sheet has them.

Every character is invented and every contact detail is on a reserved example domain, so the
fixtures pass the personal data checks on their own terms rather than by exemption.
"""
import base64, json, os, re, sys, unicodedata

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
SRC = os.path.join(ROOT, "tools/fixtures/characters.md")
STAMP = "2026-08-09 12:00:00"
# the default section order of a stored document (orderKeys in internal/resume/store.go)
ORDER = "experiences,education,licences,skills,languages,activities"

OUT = {
    "Mara Castellanos": ["static/demo.json", "internal/resume/testdata/fixture.json"],
    "Tobias Reinholt": ["internal/resume/testdata/bigfixture.json"],
    "Ingrid Solheim": [],  # a spare character sheet, written nowhere
    "Noor Hendriks": ["internal/resume/testdata/dutchfixture.json"],
}
# the one destination that carries the example descriptions
EXAMPLE = "static/demo.json"

# A date as the sheets write it: "2019-09" or a bare year.
DATE = r"\d{4}(?:-\d{2})?"


def photo(full_name):
    """A character's portrait, if one is kept for them under photos/, base64 as the document
    stores it. The file has to be what an upload would have left behind: square, 600px, JPEG
    at quality 85, already cropped. preparePhoto in store.go is what produces that, and this
    only encodes it, so a photo kept here is indistinguishable from one somebody uploaded."""
    p = os.path.join(os.path.dirname(os.path.abspath(__file__)), "photos", slug(full_name) + ".jpg")
    if not os.path.exists(p):
        return ""
    with open(p, "rb") as f:
        return base64.b64encode(f.read()).decode()


def slug(s):
    s = unicodedata.normalize("NFKD", s).encode("ascii", "ignore").decode()
    return re.sub(r"-+", "-", re.sub(r"[^a-z0-9]+", "-", s.lower())).strip("-")


def sections(text, level):
    """Split markdown into (heading, body) at the given heading level."""
    pat = re.compile(r"^%s (.+)$" % ("#" * level), re.M)
    marks = list(pat.finditer(text))
    for i, m in enumerate(marks):
        end = marks[i + 1].start() if i + 1 < len(marks) else len(text)
        yield m.group(1).strip(), text[m.end():end]


def bullets(body):
    return [re.sub(r"\s+", " ", m.group(1)).strip()
            for m in re.finditer(r"^- (.+(?:\n(?!\s*[-*#]).+)*)", body, re.M)]


def text(block):
    """The text of an entry: its "> " lines, joined."""
    return " ".join(l[2:].strip() for l in block.splitlines() if l.startswith("> "))


def dates(line):
    """(start, end, current) from "2019-09 to 2021-12" or "2019 to present (current)"."""
    d = re.match(r"(%s)\s+to\s+(.+?)(?:\s*\(current\))?$" % DATE, line.strip())
    end = d.group(2).strip() if d else ""
    return (d.group(1) if d else "", "" if end in ("present", "") else end,
            "1" if "present" in line else "0")


# An entry with parts: a bold heading line, a dates line, then optional "> " text lines and
# optional bullets.
ENTRY = re.compile(r"^\*\*(.+?)\*\*\s*\n(.+?)\n((?:> .+\n?)*)((?:- .+\n?)*)", re.M)


def parse_character(body):
    """One character's pool, as plain lists. Nothing here knows about the storage format."""
    c = {"profile": {}, "descriptions": [], "experiences": [], "education": [],
         "credentials": [], "skills": [], "languages": [], "activities": [], "versions": [],
         "example": {}}

    for head, sec in sections(body, 3):
        if head == "Profile":
            for line in bullets(sec):
                m = re.match(r"\*\*(.+?):\*\*\s*(.*)", line)
                if m:
                    c["profile"][slug(m.group(1)).replace("-", "_")] = m.group(2).strip()

        elif head == "Profile texts":
            for m in re.finditer(r"^\d+\.\s*\*\*(.+?)\.?\*\*\s*(.+)$", sec, re.M):
                c["descriptions"].append({"label": slug(m.group(1)),
                                          "body": m.group(2).strip()})

        elif head == "Work experience":
            for m in ENTRY.finditer(sec):
                role_org = m.group(1)
                role, _, rest = role_org.partition(" — ")
                org, _, place = rest.partition(", ")
                start, end, current = dates(m.group(2))
                c["experiences"].append({
                    "role": role.strip(), "org": org.strip(), "place": place.strip(),
                    "date_start": start, "date_end": end, "is_current": current,
                    "body": text(m.group(3)), "bullets": bullets(m.group(4)),
                })

        elif head == "Education" and ENTRY.search(sec):
            # A study written like a job: "**Programme — Institution, Place**", then its
            # dates with an optional ", expected 2029-07", its text and its bullets.
            for m in ENTRY.finditer(sec):
                program, _, rest = m.group(1).partition(" — ")
                institution, _, place = rest.partition(", ")
                line = m.group(2)
                exp = re.search(r",?\s*expected\s+(%s)" % DATE, line)
                start, end, current = dates(line[:exp.start()] if exp else line)
                c["education"].append({"program": program.strip(),
                                       "institution": institution.strip(),
                                       "place": place.strip(), "date_start": start,
                                       "date_end": end, "is_current": current,
                                       "expected_end": exp.group(1) if exp else "",
                                       "body": text(m.group(3)),
                                       "bullets": bullets(m.group(4))})

        elif head == "Education":
            for line in bullets(sec):
                m = re.match(r"\*\*(.+?)\*\*\s*—\s*(.+?),\s*(\d{4}-\d{2})\s+to\s+(\d{4}-\d{2})", line)
                if m:
                    c["education"].append({"program": m.group(1).strip(),
                                           "institution": m.group(2).strip(),
                                           "date_start": m.group(3), "date_end": m.group(4),
                                           "bullets": []})

        elif head == "Licences and certificates":
            for line in bullets(sec):
                m = re.match(r"\*\*(.+?)\*\*\s*(?:—\s*(.*?))?(?:,?\s*expiry\s*(\d{4}-\d{2}))?$", line)
                if not m:
                    continue
                name, issuer, expires = m.group(1).strip(), (m.group(2) or "").strip(), m.group(3) or ""
                issuer = re.sub(r",?\s*expiry\s*\d{4}-\d{2}\s*$", "", issuer).strip()
                c["credentials"].append({"name": name, "issuer": issuer, "expires": expires})

        elif head == "Skills":
            c["skills"] = [s.strip().rstrip(".") for s in sec.strip().split(";") if s.strip()]

        elif head == "Languages":
            for line in bullets(sec):
                m = re.match(r"(.+?)\s*\((.+?)\)", line)
                if m:
                    lvl = m.group(2).split(",")[0].strip().capitalize()
                    c["languages"].append({"name": m.group(1).strip(), "level": lvl})

        elif head == "Activities and interests":
            # "**Role — Organisation**" with dates and text, before any plain "- title" line
            for m in ENTRY.finditer(sec):
                role, _, org = m.group(1).partition(" — ")
                start, end, current = dates(m.group(2))
                c["activities"].append({"title": role.strip(), "role": role.strip(),
                                        "org": org.strip(), "date_start": start,
                                        "date_end": end, "is_current": current,
                                        "body": text(m.group(3))})
            for line in bullets(ENTRY.sub("", sec)):
                c["activities"].append({"title": line.strip(), "body": ""})

        elif head == "Example descriptions":
            # "- **Role, programme or activity:** text", for the example only
            for line in bullets(sec):
                m = re.match(r"\*\*(.+?):\*\*\s*(.+)", line)
                if m:
                    c["example"][m.group(1).strip()] = m.group(2).strip()

        elif head.startswith("Version "):
            key, _, title = head.partition(": ")
            tick = re.search(r"\*\*Ticked:\*\*\s*(.+)", sec)
            job = title.split(" — ")[0].strip()
            c["versions"].append({"name": key.split()[-1], "job_title": job,
                                  "full": title.strip(),
                                  "ticked": (tick.group(1) if tick else "").lower()})
    return c


# ---------- matching a pool item against a version's prose tick list ----------

STOP = set("and or the a an of for in on with to at as by under across role roles entry "
           "entries certification certifications certificate certificates license licence "
           "both all".split())


def tokens(s):
    return {w for w in re.split(r"[^a-z0-9]+", s.lower()) if w and w not in STOP and len(w) > 2}


def ticked(probes, ticked_text):
    """True when the version's prose names this item.

    probes are the item's own identifying strings, tried one at a time. A job is named by its
    role or by its employer, never reliably by both, and an education entry is named by the
    programme rather than by the institution, so joining them into one string only dilutes the
    signal it is being matched on.

    Exact substring first, because skills and activities are quoted verbatim. Otherwise a
    majority of the item's distinctive words has to appear, which is what catches "First
    Aid/CPR certification" against "Standard First Aid and CPR Certification".
    """
    have = tokens(ticked_text)
    for probe in probes:
        t = probe.lower().strip()
        if t and t in ticked_text:
            return True
        want = tokens(probe)
        if want and match(want, have):
            return True
    return False


def match(want, have):
    hit = want & have
    # Two distinctive words carry it. "Harbor Courier role" names the Freelance Photographer job
    # at the Harbor Courier without repeating the job title, and "Amateur Radio license" names a
    # licence whose full name is four words longer, so a straight ratio is too strict.
    return len(hit) >= 2 or (len(hit) == 1 and len(want) == 1)


# ---------- the storage document ----------

def row(n, **kv):
    r = {"id": str(n), "pos": str(n - 1), "archived": "0",
         "created_at": STAMP, "updated_at": STAMP}
    r.update({k: str(v) for k, v in kv.items()})
    return r


def build(c, report, example=False):
    # the example's own descriptions, by role, programme or activity, where the sheet has none
    def body(name, own):
        return own or (c["example"].get(name, "") if example else "")

    tables = {t: [] for t in ("descriptions", "experiences", "bullets", "education",
                              "certificates", "skills", "licences", "languages",
                              "activities", "extra_lines")}
    # what each version ticks, as (kind, id)
    picks = [[] for _ in c["versions"]]

    def add(table, probes, **kv):
        r = row(len(tables[table]) + 1, **kv)
        tables[table].append(r)
        hit = False
        for i, v in enumerate(c["versions"]):
            if ticked(probes, v["ticked"]):
                picks[i].append((table, r["id"]))
                hit = True
        if not hit and table in ("experiences", "skills", "licences", "certificates",
                                 "education", "languages", "activities"):
            report.append("  no version ticks %s: %s" % (table, probes[0][:60]))
        return r["id"]

    for i, d in enumerate(c["descriptions"]):
        r = row(i + 1, label=d["label"], body=d["body"])
        tables["descriptions"].append(r)
        # one framing per version, in the order they were written
        if i < len(picks):
            picks[i].append(("descriptions", r["id"]))

    for e in c["experiences"]:
        eid = add("experiences", [e["role"], e["org"]], role=e["role"], org=e["org"],
                  place=e["place"], date_start=e["date_start"], date_end=e["date_end"],
                  is_current=e["is_current"], body=body(e["role"], e["body"]))
        for b in e["bullets"]:
            r = row(len(tables["bullets"]) + 1, body=b, experience_id=eid, education_id="")
            tables["bullets"].append(r)
            # a bullet rides with its job: every version showing the job shows its bullets
            for i, v in enumerate(c["versions"]):
                if ("experiences", eid) in picks[i]:
                    picks[i].append(("bullets", r["id"]))

    for e in c["education"]:
        sid = add("education", [e["program"]], program=e["program"],
                  institution=e["institution"], place=e.get("place", ""), note="",
                  expected_end=e.get("expected_end", ""), date_start=e["date_start"],
                  date_end=e["date_end"], body=body(e["program"], e.get("body", "")),
                  is_current=e.get("is_current", "0"))
        for b in e["bullets"]:
            r = row(len(tables["bullets"]) + 1, body=b, experience_id="", education_id=sid)
            tables["bullets"].append(r)
            for i, v in enumerate(c["versions"]):
                if ("education", sid) in picks[i]:
                    picks[i].append(("bullets", r["id"]))

    # A credential with an issuer and an expiry is a licence; a course you passed is a
    # certificate, and the year is the one it runs to.
    for cr in c["credentials"]:
        if re.search(r"licen[cs]e|permit|rijbewijs", cr["name"], re.I):
            add("licences", [cr["name"]], name=cr["name"], issuer=cr["issuer"],
                expires=cr["expires"])
        else:
            add("certificates", [cr["name"]], name=cr["name"],
                year=cr["expires"][:4] if cr["expires"] else "")

    for s in c["skills"]:
        add("skills", [s], name=s)
    for l in c["languages"]:
        add("languages", [l["name"]], name=l["name"], level=l["level"])
    for a in c["activities"]:
        add("activities", [a["title"]], title=a["title"], body=body(a["title"], a["body"]),
            role=a.get("role", ""), org=a.get("org", ""), date_start=a.get("date_start", ""),
            date_end=a.get("date_end", ""), is_current=a.get("is_current", "0"))

    lang = c["profile"].get("cv_language", "en")
    resumes, items = [], []
    for i, v in enumerate(c["versions"]):
        rid = str(i + 1)
        resumes.append(row(i + 1, job_title=v["job_title"], company="", folder=slug(v["job_title"]),
                           note=v["full"], template="double", accent="1f4e79",
                           max_pages="", show_photo="1", description="", lang=lang,
                           order=ORDER, vacancy_url=""))
        for n, (kind, iid) in enumerate(picks[i]):
            items.append({"resume_id": rid, "kind": kind, "item_id": iid,
                          "pos": str(n), "override": ""})

    p = dict(c["profile"])
    profile = {"id": "1", "full_name": p.get("full_name", ""), "headline": p.get("headline", ""),
               "city": p.get("city", ""), "country": p.get("country", ""),
               "phone": p.get("phone", ""), "email": p.get("email", ""),
               "linkedin": p.get("linkedin", ""),
               # the example prints no website, which the test fixture still carries
               "website": "" if example else p.get("website", ""),
               "extras": "", "updated_at": STAMP}
    # street and postcode are optional profile fields: a document that never held one does
    # not carry the key (optionalProfileCols in internal/resume/store.go)
    for k in ("street", "postcode"):
        if p.get(k):
            profile[k] = p[k]

    seq = {t: str(len(rows) + 1) for t, rows in tables.items()}
    return {
        "format": 3, "profile": profile, "photo": photo(profile["full_name"]), "tables": tables,
        "resumes": resumes, "resume_items": items,
        "settings": {"accent": "1f4e79", "default_template": "double", "out_dir": "",
                     "lang": lang, "order": ORDER, "show_photo": "1", "theme": "dark"},
        "seq": {k: int(v) for k, v in seq.items()},
    }


def main():
    text = open(SRC).read()
    check = "-check" in sys.argv
    for name, body in sections(text, 2):
        name = re.sub(r"^\d+\.\s*", "", name)
        dests = OUT.get(name) or []
        c = parse_character(body)
        report = []
        doc = build(c, report)
        used = {e.get(k) for t in ("experiences", "education", "activities") for e in c[t]
                for k in ("role", "program", "title")}
        for key in c["example"]:
            if key not in used:
                report.append("  no entry for the example description of %s" % key)
        counts = {k: len(v) for k, v in doc["tables"].items() if v}
        print("%-16s %s" % (name, counts))
        print("%-16s versions=%d items=%d" % ("", len(doc["resumes"]), len(doc["resume_items"])))
        for line in report:
            print(line)
        if not check:
            for dest in dests:
                path = os.path.join(ROOT, dest)
                with open(path, "w") as f:
                    json.dump(build(c, [], True) if dest == EXAMPLE else doc, f, indent=2, sort_keys=True)
                    f.write("\n")
                print("%-16s -> %s" % ("", dest))


if __name__ == "__main__":
    main()
