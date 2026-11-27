// Package eggs holds QNibbler's easter eggs. They never reach the server.
package eggs

import (
	"fmt"
	"time"

	"QNibbler/internal/resultset"
	"QNibbler/internal/sqlguard"
)

// IsCoffee recognises a query on the (nonexistent) view pg_stat_coffee:
// "select * from pg_stat_coffee", "select count(*) from pg_catalog.pg_stat_coffee",
// "table pg_stat_coffee", with any case, spacing, comments and a ';'.
func IsCoffee(sql string) bool {
	stmts := sqlguard.Split(sql)
	if len(stmts) != 1 {
		return false
	}
	w := stmts[0]
	n := len(w)
	if n < 2 || w[n-1] != "PG_STAT_COFFEE" {
		return false
	}
	prev := w[n-2]
	if prev == "PG_CATALOG" && n >= 3 {
		prev = w[n-3]
	}
	switch w[0] {
	case "TABLE":
		return n == 2 || (n == 3 && w[1] == "PG_CATALOG")
	case "SELECT":
		return prev == "FROM"
	}
	return false
}

// CoffeeNote is shown above the result.
const CoffeeNote = "Easter egg: pg_stat_coffee does not exist in PostgreSQL (yet). " +
	"QNibbler made this result itself; nothing was sent to the server. Time for a break?"

// Coffee is the result of pg_stat_coffee. The cups grow with the queries run
// in this session, so a busy DBA sees a busy coffee machine.
func Coffee(now time.Time, queriesRun int) *resultset.Result {
	extra := queriesRun / 5
	at := func(minutesAgo int) string {
		return now.Add(-time.Duration(minutesAgo) * time.Minute).Format("15:04")
	}
	r := &resultset.Result{
		Columns: []string{"beverage", "cups", "strength", "state", "last_brewed", "comment"},
		Tag:     "SELECT 6",
	}
	rows := [][]string{
		{"espresso", fmt.Sprint(3 + extra), "strong", "consumed", at(12), "the default isolation level of a DBA"},
		{"black coffee", fmt.Sprint(2 + extra/2), "medium", "consumed", at(47), "no sugar, no indexes"},
		{"cappuccino", "1", "mild", "consumed", at(95), "foam is just bloat"},
		{"double espresso", "1", "very strong", "brewing", at(0), "running in the background"},
		{"tea", "1", "weak", "cold, forgotten", at(180), "idle in transaction since this morning"},
		{"decaf", "0", "", "never", "", "why?"},
	}
	for _, row := range rows {
		cells := make([]*string, len(row))
		for i := range row {
			if row[i] != "" {
				v := row[i]
				cells[i] = &v
			}
		}
		r.AddRow(cells)
	}
	r.Duration = 300 * time.Microsecond
	return r
}
