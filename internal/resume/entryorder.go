package resume

import (
	"slices"
	"strconv"
	"strings"
)

// Every saved version keeps its own order of the entries of every list. It holds one column per
// table, orderColumn, with the ids of all its rows, shown or hidden, in that version's order. The
// full list keeps its order on the rows themselves, in pos, and a new version starts from it.
//
// A list with dates reads newest first until a row in it is dragged. Which of those lists were
// dragged in a version is in its manualKey column, the way the "manual_order." settings say it
// for the full list.

const manualKey = "manual_order"

func orderColumn(table string) string { return "order_" + table }

// orderColumns is the column of every table, for copying a version.
func orderColumns() []string {
	cols := make([]string, 0, len(poolTables))
	for _, t := range poolTables {
		cols = append(cols, orderColumn(t))
	}
	return cols
}

// splitList reads a stored comma separated list; an empty one has no parts.
func splitList(v string) []string {
	return slices.DeleteFunc(strings.Split(v, ","), func(p string) bool { return p == "" })
}

// rowsIn is every row of a table in the order of one resume: the open version's own, or the full
// list's for resumeID "". The rows are copies, as rowsOf gives.
func rowsIn(db *Store, resumeID, table string) []map[string]string {
	v := db.row("resumes", resumeID)
	if resumeID == "" || v == nil {
		return rowsOf(db, table, orderOf(db, table))
	}
	at := map[string]int{}
	list := splitList(v[orderColumn(table)])
	for i, id := range list {
		at[id] = i
	}
	rows := rowsOf(db, table, byPos)
	for i, r := range rows {
		// a row the version does not list comes after the ones it does
		n, ok := at[r["id"]]
		if !ok {
			n = len(list) + i
		}
		r["pos"] = strconv.Itoa(n)
	}
	o := ownOrder(table)
	if slices.Contains(splitList(v[manualKey]), table) {
		o = byPos
	}
	return sortRows(rows, o)
}

// reorderIn puts rows of one table in the order given, in one version. The ids may be part of the
// table, such as the bullet points of one job: they trade places among themselves and every
// other row stays where it is.
func reorderIn(db *Store, resumeID, table string, ids []string) {
	v := db.row("resumes", resumeID)
	list := idList(rowsIn(db, resumeID, table))
	var moved []string
	for _, id := range ids {
		if slices.Contains(list, id) && !slices.Contains(moved, id) {
			moved = append(moved, id)
		}
	}
	next := 0
	for i, id := range list {
		if slices.Contains(moved, id) {
			list[i] = moved[next]
			next++
		}
	}
	v[orderColumn(table)], v["updated_at"] = strings.Join(list, ","), now()
	if manual := splitList(v[manualKey]); ownOrder(table) != byPos && !slices.Contains(manual, table) {
		v[manualKey] = strings.Join(append(manual, table), ",")
	}
}

// adoptEntryOrder gives a version the orders it does not hold yet, from the full list. That is
// every order for a new version and for one written before a version kept its own, which printed
// in the order of the full list. A list it does hold is made whole: ids of rows that are gone and
// repeated ones are dropped, and a row it misses goes at the end.
func adoptEntryOrder(db *Store, v map[string]string) {
	if _, ok := v[manualKey]; !ok {
		var manual []string
		for _, t := range poolTables {
			if ownOrder(t) != byPos && orderOf(db, t) == byPos {
				manual = append(manual, t)
			}
		}
		v[manualKey] = strings.Join(manual, ",")
	}
	for _, t := range poolTables {
		all := idList(rowsOf(db, t, byPos))
		var list []string
		for _, id := range append(splitList(v[orderColumn(t)]), all...) {
			if slices.Contains(all, id) && !slices.Contains(list, id) {
				list = append(list, id)
			}
		}
		v[orderColumn(t)] = strings.Join(list, ",")
	}
}

// placeInVersions gives a new row its place in every version: at the end, or for a job by its
// date, so one added later still lands in the right place in a list that was dragged.
func placeInVersions(db *Store, table string, row map[string]string) {
	if !slices.Contains(poolTables, table) {
		return
	}
	for _, v := range db.Resumes {
		list := splitList(v[orderColumn(table)])
		at := len(list)
		if table == "experiences" {
			at = 0
			for _, e := range db.table(table) {
				if e["date_start"] > row["date_start"] && slices.Contains(list, e["id"]) {
					at++
				}
			}
		}
		v[orderColumn(table)] = strings.Join(slices.Insert(list, at, row["id"]), ",")
	}
}

// dropFromVersions takes a deleted row out of the order of every version.
func dropFromVersions(db *Store, table, id string) {
	if !slices.Contains(poolTables, table) {
		return
	}
	for _, v := range db.Resumes {
		list := slices.DeleteFunc(splitList(v[orderColumn(table)]), func(have string) bool { return have == id })
		v[orderColumn(table)] = strings.Join(list, ",")
	}
}

func idList(rows []map[string]string) []string {
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r["id"])
	}
	return ids
}
