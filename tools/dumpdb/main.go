// dumpdb is a throwaway: it reads a CV Index SQLite database and writes the storage document
// OffGridResume keeps in IndexedDB. It exists only to produce demo.json from the Milan de
// Ridder fixture (PLAN.md step 2.6) and is not part of the application. It lives in its own
// module so the main one never acquires a dependency on modernc.org/sqlite.
//
//	go run ./tools/dumpdb /path/to/cv.db > dist/demo.json
package main

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"

	_ "modernc.org/sqlite"
)

// The pool tables, in registry order, plus the two that hang off them.
var tables = []string{"descriptions", "experiences", "bullets", "education", "certificates",
	"skills", "licences", "languages", "activities", "extra_lines"}

type doc struct {
	Format   int                            `json:"format"`
	Profile  map[string]string              `json:"profile"`
	Photo    string                         `json:"photo"`
	Tables   map[string][]map[string]string `json:"tables"`
	CVs      []map[string]string            `json:"cvs"`
	Items    []map[string]string            `json:"cv_items"`
	Settings map[string]string              `json:"settings"`
	Seq      map[string]int                 `json:"seq"`
}

func rowsOf(db *sql.DB, q string) []map[string]string {
	rows, err := db.Query(q)
	if err != nil {
		fmt.Fprintln(os.Stderr, q, err)
		os.Exit(1)
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var out []map[string]string
	for rows.Next() {
		cells := make([]any, len(cols))
		for i := range cells {
			cells[i] = new(sql.NullString)
		}
		rows.Scan(cells...)
		m := map[string]string{}
		for i, c := range cols {
			m[c] = cells[i].(*sql.NullString).String
		}
		out = append(out, m)
	}
	return out
}

func main() {
	src := os.Args[1]
	// A name rather than a path builds one of the two render-test fixtures from the original
	// SQL first, so those documents are converted from the statements the desktop program's
	// tests used rather than transcribed by hand.
	// Read-only for a real cv.db, because the desktop app writes backups beside whatever
	// database it opens and the repo's own file must never be touched. A fixture we just built
	// in a temp directory has nothing to protect and cannot be opened read-only anyway, since
	// setting the journal mode is itself a write.
	dsn := "file:" + src + "?mode=ro&_pragma=journal_mode(WAL)"
	if src == "fixture" || src == "bigfixture" {
		dsn = "file:" + fixtureDB(src)
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		panic(err)
	}
	d := doc{Format: 1, Tables: map[string][]map[string]string{},
		Settings: map[string]string{}, Seq: map[string]int{}}

	d.Profile = rowsOf(db, "SELECT * FROM profile WHERE id=1")[0]
	for _, t := range tables {
		rows := rowsOf(db, "SELECT * FROM "+t+" ORDER BY id")
		if rows == nil {
			rows = []map[string]string{}
		}
		d.Tables[t] = rows
	}
	d.CVs = rowsOf(db, "SELECT * FROM cvs ORDER BY id")
	d.Items = rowsOf(db, "SELECT cv_id, kind, item_id, pos, IFNULL(override,'') AS override FROM cv_items ORDER BY cv_id, kind, item_id")
	for _, r := range rowsOf(db, "SELECT key, value FROM settings") {
		d.Settings[r["key"]] = r["value"]
	}

	// next id per table, so an insert in the browser cannot collide with a fixture row
	for _, t := range append(append([]string{}, tables...), "cvs") {
		var n sql.NullInt64
		db.QueryRow("SELECT MAX(id) FROM " + t).Scan(&n)
		d.Seq[t] = int(n.Int64) + 1
	}

	var img []byte
	db.QueryRow("SELECT image FROM photo WHERE id=1").Scan(&img)
	d.Photo = base64.StdEncoding.EncodeToString(img)

	out, err := json.MarshalIndent(d, "", " ")
	if err != nil {
		panic(err)
	}
	os.Stdout.Write(append(out, '\n'))

	// a one-line census on stderr, so the fixture can be eyeballed without opening the file
	keys := make([]string, 0, len(d.Tables))
	for k := range d.Tables {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Fprint(os.Stderr, "rows:")
	for _, k := range keys {
		fmt.Fprint(os.Stderr, " "+k+"="+strconv.Itoa(len(d.Tables[k])))
	}
	fmt.Fprintf(os.Stderr, " cvs=%d cv_items=%d photo=%dB\n", len(d.CVs), len(d.Items), len(img))
}
