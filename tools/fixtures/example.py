#!/usr/bin/env python3
"""example.py - turn tools/fixtures/example.md into static/demo.json, the example behind the
Show example button.

    tools/fixtures/example.py                 write static/demo.json
    tools/fixtures/example.py -check          parse and report, write nothing
    tools/fixtures/example.py -photo FILE     use this JPEG as the portrait

The example is its own person and no test reads the person by name, so it can show every field and every
setting the editor has without moving a fixture or a golden page. build.py makes the test
characters; this makes only static/demo.json.

The portrait is read from tools/fixtures/example-portrait.b64, the base64 text the document
stores. It is text and not a JPEG, so the repository holds no new binary file. -photo encodes a
JPEG from disk instead. Like an upload, it has to be square, 600px and already cropped.

The document is written in format 4 (see internal/resume/store.go). The sheet says which entries
each version ticks, by exact name, and the script stops on a name that matches nothing.
"""
import base64, json, os, re, sys

from build import ENTRY, ORDER, ROOT, STAMP, bullets, dates, row, sections, slug, text

HERE = os.path.dirname(os.path.abspath(__file__))
SRC = os.path.join(HERE, "example.md")
PHOTO = os.path.join(HERE, "example-portrait.b64")
DEST = os.path.join(ROOT, "static/demo.json")

# the six accents of internal/resume/render.go, by the name the picker shows
ACCENTS = {"charcoal": "1a1a1a", "slate": "2f4f4f", "deep blue": "1f4e79", "teal": "115e59",
           "plum": "4b2e5e", "burgundy": "6b2737"}
# the personal details a resume can hide, in the order of the form (profileFields in ui.go)
DETAILS = ["full_name", "phone", "email", "street", "postcode", "city", "country", "linkedin"]
SECTIONS = ORDER.split(",")


def fail(msg):
    sys.exit("example.py: " + msg)


def names(value):
    """A "; " list from the sheet, empty for "none"."""
    return [] if value.strip().lower() == "none" else [v.strip() for v in value.split(";") if v.strip()]


def fields(sec):
    """The "- **Name:** value" lines of a section as a dict, in order."""
    out = {}
    for line in bullets(sec):
        m = re.match(r"\*\*(.+?):\*\*\s*(.*)", line)
        if m:
            out[m.group(1).strip()] = m.group(2).strip()
    return out


def parse(body):
    c = {"profile": {}, "own": [], "texts": [], "jobs": [], "studies": [], "licences": [],
         "certificates": [], "skills": [], "languages": [], "activities": [], "full": {},
         "versions": []}
    for head, sec in sections(body, 3):
        if head == "Profile":
            c["profile"] = {slug(k).replace("-", "_"): v for k, v in fields(sec).items()}
        elif head == "Own fields":
            c["own"] = list(fields(sec).items())
        elif head == "Profile texts":
            for label, t in sections(sec, 4):
                m = re.search(r"^\*\*Headline:\*\*\s*(.+)$", t, re.M)
                para = re.sub(r"^\*\*Headline:\*\*.*$", "", t, flags=re.M)
                c["texts"].append({"label": label, "headline": m.group(1).strip() if m else "",
                                   "body": re.sub(r"\s+", " ", para).strip()})
        elif head == "Work experience":
            for m in ENTRY.finditer(sec):
                role, _, rest = m.group(1).partition(" at ")
                org, _, place = rest.partition(", ")
                start, end, cur = dates(m.group(2))
                c["jobs"].append({"role": role, "org": org, "place": place, "date_start": start,
                                  "date_end": end, "is_current": cur, "body": text(m.group(3)),
                                  "bullets": bullets(m.group(4))})
        elif head == "Education":
            for m in ENTRY.finditer(sec):
                program, _, rest = m.group(1).partition(" at ")
                inst, _, place = rest.partition(", ")
                start, end, cur = dates(m.group(2))
                c["studies"].append({"program": program, "institution": inst, "place": place,
                                     "date_start": start, "date_end": end, "is_current": cur,
                                     "body": text(m.group(3)), "bullets": bullets(m.group(4))})
        elif head == "Licences and certificates":
            for line in bullets(sec):
                m = re.match(r"\*\*(.+?)\*\*(?:\s+from\s+(.+?))?,\s*(?:valid until\s+)?(\d{4}(?:-\d{2})?)$", line)
                if not m:
                    fail("cannot read the licence line: " + line)
                if "valid until" in line:
                    c["licences"].append({"name": m.group(1), "issuer": m.group(2) or "",
                                          "expires": m.group(3)})
                else:
                    c["certificates"].append({"name": m.group(1), "year": m.group(3)})
        elif head == "Skills":
            c["skills"] = [s.strip().rstrip(".") for s in sec.strip().split(";") if s.strip()]
        elif head == "Languages":
            for line in bullets(sec):
                m = re.match(r"(.+?)\s*\((.+?)\)$", line)
                c["languages"].append({"name": m.group(1).strip(), "level": m.group(2).strip()})
        elif head == "Activities and interests":
            for m in ENTRY.finditer(sec):
                title, role, org = (m.group(1).split(" / ") + ["", ""])[:3]
                start, end, cur = dates(m.group(2))
                c["activities"].append({"title": title, "role": role, "org": org,
                                        "date_start": start, "date_end": end, "is_current": cur,
                                        "body": text(m.group(3))})
        elif head == "Full list":
            c["full"] = fields(sec)
        elif head.startswith("Version: "):
            v = fields(sec)
            v["name"] = head[len("Version: "):].strip()
            c["versions"].append(v)
    return c


def portrait(path):
    if path:
        with open(path, "rb") as f:
            return base64.b64encode(f.read()).decode()
    if not os.path.exists(PHOTO):
        return ""
    with open(PHOTO) as f:
        return "".join(f.read().split())


def build(c, photo):
    tables = {t: [] for t in ("descriptions", "experiences", "bullets", "education", "certificates",
                              "skills", "licences", "languages", "activities", "extra_lines")}
    by = {t: {} for t in tables}  # table -> key -> id

    def add(table, key, **kv):
        r = row(len(tables[table]) + 1, **kv)
        tables[table].append(r)
        by[table][key] = r["id"]
        return r

    for t in c["texts"]:
        add("descriptions", t["label"], label=t["label"], headline=t["headline"], body=t["body"])
    for e in c["jobs"]:
        j = add("experiences", e["role"], role=e["role"], org=e["org"], place=e["place"],
                date_start=e["date_start"], date_end=e["date_end"], is_current=e["is_current"],
                body=e["body"])
        for b in e["bullets"]:
            add("bullets", (e["role"], b), body=b, experience_id=j["id"], education_id="")
    for e in c["studies"]:
        s = add("education", e["program"], program=e["program"], institution=e["institution"],
                place=e["place"], note="", expected_end="", date_start=e["date_start"],
                date_end=e["date_end"], is_current=e["is_current"], body=e["body"])
        for b in e["bullets"]:
            add("bullets", (e["program"], b), body=b, experience_id="", education_id=s["id"])
    for e in c["licences"]:
        add("licences", e["name"], **e)
    for e in c["certificates"]:
        add("certificates", e["name"], **e)
    for s in c["skills"]:
        add("skills", s, name=s)
    for e in c["languages"]:
        add("languages", e["name"], **e)
    for e in c["activities"]:
        add("activities", e["title"], **e)
    for label, value in c["own"]:
        add("extra_lines", label, label=label, value=value)

    def pick(table, name, where):
        if name not in by[table]:
            fail("%s: no %s called %r" % (where, table, name))
        return by[table][name]

    # The full list: what is hidden there is the row's own flag, and one profile text shows.
    for name in names(c["full"].get("Hidden entries", "")):
        for table in ("experiences", "skills", "education", "activities", "languages"):
            if name in by[table]:
                tables[table][int(by[table][name]) - 1]["archived"] = "1"
                break
        else:
            fail("full list: nothing called %r to hide" % name)
    for r in tables["descriptions"][1:]:
        r["archived"] = "1"

    def hidden_details(value, where):
        out = [] if value.strip().lower() == "none" else [f.strip() for f in value.split(",")]
        for f in out:
            if f not in DETAILS:
                fail("%s: %r is not a personal detail" % (where, f))
        return ",".join(f for f in DETAILS if f in out)

    resumes, items = [], []
    for i, v in enumerate(c["versions"]):
        rid, where = str(i + 1), "version " + v["name"]
        accent = ACCENTS.get(v["Accent"].lower())
        order = [k.strip() for k in v["Order"].split(",")]
        if not accent or sorted(order) != sorted(SECTIONS) or v["Template"] not in ("double", "single", "ats"):
            fail(where + ": accent, template or order is not one the editor offers")
        own = [pick("extra_lines", n, where) for n in names(v["Hidden fields"])]
        resumes.append(row(i + 1, job_title=v["name"], company=v["Company"], folder=slug(v["Company"]),
                           template=v["Template"], accent=accent, max_pages="1",
                           show_photo="1" if v["Photo"] == "yes" else "0",
                           description=v["Description"], lang=v["Language"], order=",".join(order),
                           vacancy_url="", hidden=hidden_details(v["Hidden details"], where),
                           hidden_own=",".join(sorted(own, key=int))))
        ticks = [("descriptions", pick("descriptions", v["Profile text"], where))]
        for e in c["jobs"]:
            if e["role"] in names(v["Jobs"]):
                ticks.append(("experiences", by["experiences"][e["role"]]))
                ticks += [("bullets", by["bullets"][(e["role"], b)]) for b in e["bullets"]]
        for e in c["studies"]:
            if e["program"] in names(v["Studies"]):
                ticks.append(("education", by["education"][e["program"]]))
                ticks += [("bullets", by["bullets"][(e["program"], b)]) for b in e["bullets"]]
        for n in names(v["Jobs"]):
            pick("experiences", n, where)
        for n in names(v["Studies"]):
            pick("education", n, where)
        for n in names(v["Licences and certificates"]):
            table = "licences" if n in by["licences"] else "certificates"
            ticks.append((table, pick(table, n, where)))
        for n in names(v["Skills"]):
            ticks.append(("skills", pick("skills", n, where)))
        for n in names(v["Languages"]):
            ticks.append(("languages", pick("languages", n, where)))
        for n in names(v["Activities"]):
            ticks.append(("activities", pick("activities", n, where)))
        for n, (kind, iid) in enumerate(ticks):
            items.append({"resume_id": rid, "kind": kind, "item_id": iid, "pos": str(n), "override": ""})

    p = c["profile"]
    profile = {k: p.get(k, "") for k in ("full_name", "city", "country", "phone", "email", "linkedin")}
    profile.update({"id": "1", "website": "", "extras": "", "updated_at": STAMP,
                    "hidden": hidden_details(c["full"].get("Hidden details", "none"), "full list")})
    for k in ("street", "postcode"):
        if p.get(k):
            profile[k] = p[k]
    return {
        "format": 4, "profile": profile, "photo": photo, "tables": tables,
        "resumes": resumes, "resume_items": items,
        "settings": {"accent": ACCENTS["deep blue"], "default_template": "double", "out_dir": "",
                     "lang": "en", "order": ORDER, "show_photo": "1", "theme": "dark"},
        "seq": {t: len(rows) + 1 for t, rows in tables.items()},
    }


def main():
    photo_file = sys.argv[sys.argv.index("-photo") + 1] if "-photo" in sys.argv else ""
    sheet = open(SRC).read()
    for name, body in sections(sheet, 2):
        c = parse(body)
        doc = build(c, portrait(photo_file))
        counts = {k: len(v) for k, v in doc["tables"].items() if v}
        print("%-16s %s" % (name, counts))
        print("%-16s versions=%d items=%d photo=%d bytes" % ("", len(doc["resumes"]),
                                                               len(doc["resume_items"]), len(doc["photo"])))
        if "-check" not in sys.argv:
            with open(DEST, "w") as f:
                json.dump(doc, f, indent=2, sort_keys=True)
                f.write("\n")
            print("%-16s -> static/demo.json" % "")


if __name__ == "__main__":
    main()
