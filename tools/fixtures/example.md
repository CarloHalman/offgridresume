# The example

The person behind the Show example button. The person is invented. The name is the Dutch word for
example, every web address and mail address sits on a reserved example domain, the phone number
is in a fictional range, and the employers and schools are made up. The portrait is a simple
cartoon drawn in code, not a picture of anyone. The sheet is written to use every field and every
setting the editor offers, so a visitor sees each of them filled in once. It is separate from the
test characters in `characters.md`, so changing it moves no fixture and no golden page.

`tools/fixtures/example.py` turns it into `static/demo.json`. Names in the version lists must be
spelled exactly as the entry they tick, and the script stops on one that matches nothing.

## Sam Voorbeeld

### Profile

- **Full name:** Sam Voorbeeld
- **Street:** Voorbeeldstraat 1
- **Postcode:** 1234 AB
- **City:** Voorbeeldstad
- **Country:** Netherlands
- **Phone:** +31 6 0000 0000
- **Email:** sam.voorbeeld@example.com
- **LinkedIn:** example.com/in/sam-voorbeeld
- **Photo:** `tools/fixtures/example-portrait.b64`, a simple cartoon drawn in code.

### Own fields

The value is what prints. The name is only for the editor. A value that holds a web address
prints as a link.

- **Portfolio:** example.com/sam-voorbeeld/portfolio
- **Availability:** Available from 1 March, one month notice
- **Driving licence:** Category B, own car

### Profile texts

#### Team leader

**Headline:** Team leader who keeps the shelves full and the team happy.

Team leader with nine years in garden centres and plant retail. I plan the weekly rota, keep the stock fresh and the displays inviting, and help customers choose plants that will thrive at home. Calm on a busy spring Saturday, and glad to leave a team better trained than I found it.

#### Department manager

**Headline:** Department manager who builds teams and routines that hold.

Hands on manager who has guided a team of twelve through the busiest seasons of a garden centre with sixty thousand visitors a year. I set the weekly plan, coach new colleagues and report to the owner in short, plain figures.

#### Teamleider

**Headline:** Teamleider met oog voor klant en collega.

Teamleider met negen jaar ervaring in tuincentra en plantenhandel. Ik maak het weekrooster, houd de voorraad vers en de presentatie uitnodigend, en help klanten planten kiezen die thuis goed groeien.

#### Short text

Team leader with nine years in garden centres and plant retail.

### Work experience

**Team Leader Plants at Tuincentrum Voorbeeldhof, Voorbeeldstad**
2021-03 to present (current)
> Runs the plant hall of a garden centre that welcomes sixty thousand visitors a year.
- Plan the weekly rota for a team of twelve, with extra hands for the spring season.
- Cut plant waste by a third in two years by changing the order rhythm and the watering routine.
- Coach three new colleagues each season and teach them to advise customers.
- Hold the monthly stock count with the owner and the purchasing team.

**Assistant Manager at Kwekerij De Voorbeeldbloem, Voorbeelddorp**
2017-08 to 2021-02
> Helped lead a small plant nursery that sold to shops and to the public.
- Packed and shipped weekly orders for forty shops.
- Set up a simple planting calendar, so every grower knew what to sow and when.
- Introduced a short morning meeting before every shift.

**Sales Assistant at Plantenwinkel Voorbeeldlaan, Voorbeeldstad**
2014-09 to 2017-07
> First job after school, in a small shop for houseplants and garden supplies.
- Advised customers on plants, pots and soil.
- Kept the shop window fresh with a new display every month.

**Warehouse Helper at Voorbeeld Logistiek, Voorbeeldhaven**
2011-09 to 2014-08
> Part time job beside my studies, picking orders and loading trucks.
- Picked and packed orders for eight trucks a day.
- Showed new colleagues how the scanner works.

### Education

**Part time Associate Degree Retail Management at Voorbeeld Hogeschool, Voorbeeldstad**
2024-09 to present (current)
> Evening programme on running a shop, with a project on reducing waste.
- Courses in stock planning, team leadership and finance for small shops.

**Vocational Diploma Horticulture at Voorbeeld Vakcollege, Voorbeeldstad**
2010-09 to 2014-07
> Four year programme with a minor in garden design.
- Final project: a planting plan for a small town square.

### Licences and certificates

A licence has an issuer and a date it is valid until. A certificate has a year.

- **Driving licence B** from Example Transport Office, valid until 2031-05
- **Company first aid responder licence** from Example First Aid Society, valid until 2027-11
- **Forklift operator certificate**, 2016
- **Plant protection basics**, 2019
- **Retail team leader course**, 2020

### Skills

Team leadership; rota planning; plant care knowledge; customer advice; stock control and ordering; cash register and payments; visual display; coaching new colleagues; handling complaints; cooperation with suppliers; safe working and first aid; seasonal planning; reducing waste; basic spreadsheets.

### Languages

- Dutch (Native)
- English (B2)
- German (B1)
- French (A2)

### Activities and interests

A title, then optionally a role and an organisation, separated by a slash.

**Garden club / Coach / Voorbeeld Garden Club**
2019-02 to present (current)
> Every other Saturday I teach children aged nine to twelve to grow vegetables in a school garden.

**Neighbourhood market / Organiser / Voorbeeld Market Group**
2018-01 to 2022-12
> Organised four plant swap markets a year for about eighty neighbours, from finding stalls to booking the square.

**Open water swimming**
no dates
> A swim in the lake most summer mornings, and two charity swims.

**Board games**
no dates

### Full list

What the full list leaves out, before any version is made from it.

- **Hidden details:** none
- **Hidden entries:** Warehouse Helper

### Version: Team Leader Plants

- **Company:** Example Garden World
- **Description:** For a team leader post at a garden centre. Leads with the plant knowledge and the team experience.
- **Template:** double
- **Accent:** Deep blue
- **Language:** en
- **Photo:** yes
- **Profile text:** Team leader
- **Order:** experiences, education, licences, skills, languages, activities
- **Hidden details:** none
- **Hidden fields:** none
- **Jobs:** Team Leader Plants; Assistant Manager; Sales Assistant
- **Studies:** Part time Associate Degree Retail Management; Vocational Diploma Horticulture
- **Licences and certificates:** Driving licence B; Forklift operator certificate; Plant protection basics; Retail team leader course
- **Skills:** Team leadership; rota planning; plant care knowledge; customer advice; stock control and ordering; cash register and payments; visual display; coaching new colleagues; seasonal planning; reducing waste
- **Languages:** Dutch; English; German
- **Activities:** Neighbourhood market; Garden club

### Version: Department Manager

- **Company:** Example Home and Garden
- **Description:** For a department manager post. Puts the coaching and the planning first, in one column with the skills on top, and leaves the home address off.
- **Template:** single
- **Accent:** Teal
- **Language:** en
- **Photo:** yes
- **Profile text:** Department manager
- **Order:** skills, experiences, education, licences, languages, activities
- **Hidden details:** street, postcode
- **Hidden fields:** Driving licence
- **Jobs:** Team Leader Plants; Assistant Manager; Warehouse Helper
- **Studies:** Part time Associate Degree Retail Management; Vocational Diploma Horticulture
- **Licences and certificates:** Company first aid responder licence; Plant protection basics; Retail team leader course
- **Skills:** Team leadership; coaching new colleagues; rota planning; stock control and ordering; seasonal planning; handling complaints; reducing waste
- **Languages:** Dutch; English
- **Activities:** Garden club; Neighbourhood market; Board games

### Version: Teamleider

- **Company:** Voorbeeld Tuinwereld
- **Description:** Voor een Nederlandse werkgever: in het Nederlands, als platte tekst zonder foto voor een sollicitatieportaal, met adres en postcode.
- **Template:** ats
- **Accent:** Charcoal
- **Language:** nl
- **Photo:** no
- **Profile text:** Teamleider
- **Order:** experiences, skills, education, licences, languages, activities
- **Hidden details:** linkedin
- **Hidden fields:** Portfolio
- **Jobs:** Team Leader Plants; Assistant Manager; Sales Assistant
- **Studies:** Part time Associate Degree Retail Management; Vocational Diploma Horticulture
- **Licences and certificates:** Driving licence B; Forklift operator certificate; Plant protection basics
- **Skills:** Team leadership; rota planning; plant care knowledge; customer advice; stock control and ordering; cash register and payments; handling complaints; reducing waste
- **Languages:** Dutch; English; German; French
- **Activities:** Garden club
