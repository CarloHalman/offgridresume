package main

// The two render-test fixtures, converted rather than retyped.
//
// render_test.go and render_layout_test.go seeded themselves with SQL against a real SQLite
// database. This project has no SQLite, so the fixtures had to become storage documents. The
// safe way to do that is not to transcribe the rows into Go by hand, which is a silent
// transcription error waiting to happen in the one place that must not have one: it is to run
// the ORIGINAL statements against a real SQLite database, exactly as the desktop program's
// tests ran them, and dump what comes out.
//
// Everything below the schema is copied verbatim from
// /path/to/cv-index/{render_test.go,render_layout_test.go} at 152fba8.
// Do not tidy it. Its whole value is being the same statements.
//
//	go run ./tools/dumpdb fixture    > testdata/fixture.json
//	go run ./tools/dumpdb bigfixture > testdata/bigfixture.json

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
)

func fixtureDB(which string) string {
	dir, err := os.MkdirTemp("", "fix")
	if err != nil {
		panic(err)
	}
	path := filepath.Join(dir, which+".db")

	schema, err := os.ReadFile("/path/to/cv-index/schema.sql")
	if err != nil {
		panic(err)
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		panic(err)
	}
	if _, err := db.Exec(string(schema)); err != nil {
		panic(err)
	}
	// the templates table is seeded from the Go render registry on open, and cvs.template is a
	// foreign key into it
	for _, k := range []string{"double", "single", "ats"} {
		db.Exec(`INSERT OR IGNORE INTO templates (key,name,description,has_photo,default_max_pages)
			VALUES (?,?,'',1,1)`, k, k)
	}

	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", q, err)
			os.Exit(1)
		}
	}

	switch which {
	case "fixture":
		exec(`UPDATE profile SET full_name='Daan de Jong',
			headline='Document Controller · Information Management',
			city='Amsterdam', country='Netherlands',
			phone='+31 6 12345678', email='daan@example.nl',
			linkedin='linkedin.com/in/daandejong' WHERE id=1`)
		exec(`INSERT INTO descriptions (label, body) VALUES ('standard',
			'Document controller with five years of experience in document control and digital archiving.')`)
		exec(`INSERT INTO experiences (id, role, org, place, date_start, is_current, pos)
			VALUES (1,'Document controller project management','Voorbeeld Infra B.V.','Rijswijk','2021-03',1,0)`)
		exec(`INSERT INTO experiences (id, role, org, place, date_start, date_end, pos)
			VALUES (2,'Information management officer','Andere Organisatie','Amsterdam','2019-01','2021-02',1)`)
		exec(`INSERT INTO bullets (experience_id, body, pos) VALUES
			(1,'Managed the DMS for 12 running projects.',0),
			(1,'Key user SharePoint and M365.',1),
			(2,'Digitised 40,000 files.',0)`)
		exec(`INSERT INTO education (program, institution, date_start, expected_end)
			VALUES ('Industrial Engineering and Management, BSc','Hogeschool Voorbeeld','2026','2030')`)
		exec(`INSERT INTO certificates (name, year) VALUES ('Lean Six Sigma Yellow Belt','2024')`)
		exec(`INSERT INTO skills (name, pos) VALUES
			('SharePoint',0), ('Relatics',1), ('Power Query',2)`)
		exec(`INSERT INTO languages (name, level) VALUES ('Dutch','native'), ('English','C1')`)
		exec(`INSERT INTO activities (title) VALUES ('Sailing')`)

	case "bigfixture":
		exec(`UPDATE profile SET full_name='Milan de Ridder',
			headline='Accountant', city='Eindhoven', country='Netherlands',
			phone='+31 6 12 34 56 78', email='milan@example.nl' WHERE id=1`)
		exec(`INSERT INTO descriptions (label, body) VALUES ('standard',
			'Accountant with three years of experience in accounts payable, VAT and reconciliation.')`)
		roles := []string{"Financial Administrator", "Assistant Accountant", "Accounts Payable Clerk",
			"Driver", "Test Driver", "Driver Coach and Team Logistics"}
		for i, role := range roles {
			exec(`INSERT INTO experiences (id, role, org, place, date_start, date_end, pos)
				VALUES (?, ?, 'Example B.V.', 'Eindhoven', '2020-01', '2021-01', ?)`, i+1, role, i)
			exec(`INSERT INTO bullets (experience_id, body, pos) VALUES
				(?, 'Managed the full accounts payable and receivable cycle for a portfolio of over forty SME clients, processing several hundred invoices a month.', 0),
				(?, 'Prepared and filed quarterly VAT returns for two dozen clients while keeping a fully on-time submission record across every filing period.', 1),
				(?, 'Performed month-end close and bank reconciliations across multiple entities, cutting the close time from six working days to four.', 2),
				(?, 'Introduced a new approval workflow that cut invoice processing time noticeably and reduced manual data entry by several hours a week.', 3)`,
				i+1, i+1, i+1, i+1)
		}
		exec(`INSERT INTO education (program, institution, date_start, date_end)
			VALUES ('Associate Degree, Financial Administration', 'Fontys', '2022-09', '2023-06')`)
		exec(`INSERT INTO certificates (name, year) VALUES
			('Exact Online Certified User','2023'), ('VCA Basic Safety Certificate','2015')`)
		skills := []string{"Accounts payable", "Accounts receivable", "VAT returns", "Bank reconciliation",
			"Month-end close", "General ledger", "Invoice processing", "Exact Online",
			"AFAS", "Advanced Excel", "Financial reporting", "SEPA payments"}
		for i, s := range skills {
			exec(`INSERT INTO skills (name, pos) VALUES (?, ?)`, s, i)
		}
		exec(`INSERT INTO languages (name, level) VALUES ('Dutch','native'), ('English','C1')`)
		exec(`INSERT INTO activities (title, body) VALUES
			('Karting instructor','Volunteer weekend instructor for a youth karting club.')`)

	default:
		fmt.Fprintln(os.Stderr, "unknown fixture", which)
		os.Exit(2)
	}
	db.Close()
	return path
}
