# QNibbler 2 – Nibble-IT PostgreSQL Database Browser

QNibbler is a desktop tool for DBAs: a tree of ready-made queries on the left,
the result as a sortable grid and as a chart on the right, and a one-click
**health report** of the whole server as a single HTML file.

It runs on macOS, Windows and Linux (Fyne GUI, pgx driver).

```
┌──────────────────────────────────────────────────────────────────────────────┐
│ [Disconnect] │ [▶ Run] [Explain] [Stop] [Refresh] │ [Health report…]  ☑ Run on click ☐ Go to data ☑ Read-only │
├──────────────────────┬───────────────────────────────────────────────────────┤
│                      │  SQL │ Data │ Chart │ History                          │
│ ▸ Overview           │                                                       │
│ ▾ Performance        │   (sortable grid / bar · line · donut · heatmap)      │
│     Cache hit ratio  │                                                       │
│     Unused indexes   │                                                       │
│ ▸ Maintenance …      │                                                       │
├──────────────────────┴───────────────────────────────────────────────────────┤
│ ◌ 12 rows in 4 ms                      robert@db:5432/app · PostgreSQL 17.2 · read-only │
└──────────────────────────────────────────────────────────────────────────────┘
```

## What is new in version 2

Version 2 was rebuilt from the ground up but works the same way: you log in,
pick a query from the tree, look at the grid and the chart, and make an HTML
report. Your existing `config.json` and `queries.json` keep working.

**Safety**
- No password in the code and none stored anywhere. Leave the password empty
  to use the PostgreSQL password file (`~/.pgpass`) or `PGPASSWORD`, as psql does.
  *(The password that was hard-coded in version 1 is in every copy of the old
  binary; change it on the server.)*
- Sessions are **read-only** by default (`default_transaction_read_only`), switchable
  with one tick box. Anything that can change data, settings or sessions
  (including `pg_terminate_backend()`, `nextval()`, `SELECT … FOR UPDATE`) asks
  for confirmation first, also in writable mode.
- SSL mode is selectable and defaults to `prefer` (was hard-coded `disable`).
- All database values in the report are HTML-escaped.

**Stability**
- No more crashes: version 1 stopped the whole program on a chart error
  (`log.Fatal`), or on the report button without a connection.
- Queries and the report run in the background: the window stays responsive and
  **Stop** cancels the statement on the server (the connection stays usable).
- A statement timeout (default 120 s) and a row limit (default 5,000 rows kept;
  the rest is counted) protect against runaway queries.
- A lost connection is detected and offers to reconnect.
- The report file is written completely (via a temporary file) before it is opened.

**New features**
- **Built-in starter library**: 51 DBA queries in 7 folders (activity, storage,
  performance, vacuum, replication, security), many with a chart, plus a *QNibbler
  demo* folder with 2 demo queries (one a heatmap). It is used until
  the first change, which saves it as the shared query library.
- **Shared data folder** per computer for the query library, as in pgTestBuilder
  (see *Data folder* below).
- **Edit the query tree** in the window: add, edit, move and delete queries and
  folders; changes are saved to the query file at once (with a `.bak` copy).
- **SQL editor**: edit the query or type your own; Cmd/Ctrl+Enter or F5 runs; with
  text selected, only the selection runs. Scripts with several statements work.
- **Server pulse**: a separate window with nine live tiles and sparklines (connections,
  transactions/s, cache hit, locks, longest query, replication lag, rows, WAL, temp
  files and deadlocks) on its own read-only connection; click a tile to look deeper.
- **Lock tree**: who blocks whom, as a tree in a separate window (the Locks button,
  *Database › Lock tree* or the Waiting locks tile of the pulse). The sessions that
  block others without waiting themselves (the root causes) are on top in red; each
  line shows the pid, user, state, how long and the lock it waits for. A deadlock is
  marked. Right-click a session for Explain query, Cancel query or Terminate session;
  *As a table* opens *Activity › Blocked sessions*. Refreshes every 2, 5 or 10 seconds
  on its own read-only connection.
- **Storage treemap**: the tables as blocks sized by disk space, grouped per schema and
  coloured by dead rows (green, orange, red, as the health report), in a separate window
  (the Storage button or *Database › Storage treemap*). Point at a block for its sizes,
  rows and last vacuum; pick a schema in the top bar (with its number of orange and red
  tables) or click it to zoom in; zoomed in, click a table for a panel with its
  vacuum and analyze history, scans and rows written; right-click a table for its indexes.
- **Advisor**: a quick check-up of the server ("I see this, so look at that"): it runs
  every query of the library with a status rule (yours and the built-in ones), with a
  button per finding that opens the query to look at.
- **Explain** shows the query plan visually: the steps with their share of the cost,
  the heaviest in red, and findings in plain language (slow scans, wrong estimates,
  sorts spilling to disk). *Query › Explain analyze…* runs the query and measures it.
- **Grid**: click a header to sort (numeric or text, NULLs last), click a cell to
  see and copy its full value. **Filter rows…** above the grid narrows the loaded rows
  (text in any column, plus "show only rows with this value" from the
  right-click menu); the query is not changed. **Right-click** a cell: View record,
  Copy record as CSV, filter on the value, Cancel/Terminate for a pid.
  **Export…** under the grid: copy as CSV or
  tab-separated (pastes straight into Excel/Numbers columns), or save as CSV, JSON
  (numbers and booleans typed, NULL as null) or Excel .xlsx (bold frozen header with
  a filter, numbers as numbers; no extra library). Works for the detail grid too.
- **Charts**: bar, line, donut and heatmap, drawn natively in the theme colours (light and
  dark mode). Any result can be charted: pick the type and the columns in the
  Chart tab. Queries with `"graph"` in the query file open their chart directly.
  A **heatmap** takes three columns: rows, columns and a value (e.g. day, hour, count),
  as a grid in one colour from light (low) to dark (high); empty cells have no value.
  The numbers show in the cells when they fit; point at a cell for its value.
  A column whose name says percent (`pct`, `percent`, `%`) gets an axis up to 100.
  Bar, line and heatmap charts take a **colour** from the chart palette (Blue, Orange,
  Green, Red, Purple, Teal, Ochre, Pink, Slate, Brown), stored per query.
- **Auto-refresh**: "Refresh every 5 / 10 / 30 / 60 s" keeps the last query live
  (e.g. Active queries, Locks), chart included. Only for read-only queries; per session.
- **Explain, cancel or terminate a session** from any result with a `pid` column (e.g.
  Active queries): right-click the row for *Explain query* (its plan in a window of its
  own, never run), *Cancel query* or *Terminate session* (these always ask first).
- **Saved connections** (shared, no passwords) with a colour per server; a production
  server is always read-only and named in the window title.
- **Format SQL**: one click lays out the SQL (new lines, indents, keywords in
  capitals) in the SQL tab or the edit dialog; the query itself never changes.
- **History** of everything you ran, with result and time; click to load again.
- **Reports** from the query library: the built-in *Health report* (31 queries in 7
  chapters) and *Quick check* (10 queries), and your own, made in the **Report
  builder** (*Report › Report builder…*): chapters of queries, each shown as table,
  chart or both, with its own title, a row limit and if you like its own status rule.
  The HTML report has a **status per query** (OK, warning, critical, error, skipped), a
  health summary at the top, a list of findings with advice and where to look further,
  charts (bar, donut, line, heatmap, in the query's colour), collapsible SQL, "show only
  findings", dark mode and print layout. Queries the user may not run (e.g.
  `pg_hba_file_rules` without superuser) are marked *skipped* instead of breaking it.

## Building

You need Go 1.25 or later and, for the window, a C compiler (Xcode command line
tools on a Mac).

```sh
cd QNibbler
go mod tidy          # fetches/updates the modules and go.sum
go test ./...        # all specs (Ginkgo), see Tests below
go build -o QNibbler .
./QNibbler
```

Installable packages for macOS, Windows and Linux, as for pgdemo:

```sh
bash build/package.sh            # version from build/VERSION, all targets
bash build/package.sh 2.0.0 mac  # one target
```

## Tests

The tests use [Ginkgo](https://onsi.github.io/ginkgo/) with the Gomega matchers
(`go.mod`: Ginkgo v2.35.0, Gomega v1.44.0, as in pgdemo). 527 specs in 19 packages;
they need no database and no screen, and run in about a second:

```sh
go test ./...        # all specs
ginkgo -r -v         # the same, one line per spec (go install github.com/onsi/ginkgo/v2/ginkgo@latest;
                     # add $(go env GOPATH)/bin to PATH)
DUMP=1 ginkgo -v ./internal/plan     # also prints the test plans as the Explain tab shows them
```

Every package has a `<package>_suite_test.go` that hooks Ginkgo into `go test`. In
`internal/report` Ginkgo is imported as `g`, because its `Report` type would clash
with the package's own `Report`.

Writing specs (lessons from pgdemo and this conversion):

- A package-level name that Ginkgo or Gomega also exports (`Describe`, `Report`,
  `Label`, `Entry`, `Default` …) clashes with the dot imports: rename it, or import
  Ginkgo under a short name in that package.
- No `HaveKey` or `ContainElement` on a large collection inside a loop: they walk the
  whole collection every time. Build a set and check its size, or look up directly.
- An untyped constant in an `Entry` becomes an `int`: write `uint32(oidBool)` when the
  spec function takes a `uint32`.

| Package | Specs | What they check |
|---|---|---|
| QNibbler (main) | 52 | result filters (only / hide a value or NULL, OR within a column, AND across columns, labels); the pid column; the Cancel/Terminate confirmation; the status rule in the edit dialog (read and built back, refusals, versions, in words); the traffic light in the status bar; the Report builder (tree ids, labels, search, counting in words, the first line of the advice, the title of a copy, an own rule copied from the query, rules compared); the delete warning for queries in a report; the Advisor (own and built-in rules, each SQL once, look further) |
| `internal/chart` | 35 | axis scales and ticks; number formats; pie slices and the donut; the heatmap grid (order, numeric sort, empty cells, sums, limits), its colour and text colour; the colour names; the 0–100 axis of percentage columns |
| `internal/config` | 6 | a QNibble 1 settings file, the defaults, no password written, the copy from the old app folder |
| `internal/connlist` | 11 | saved connections: names, find by place, replace, colours, the file without password and with its rights |
| `internal/datadir` | 13 | the shared data folder per system, the order of finding it, the fallback with a warning, copying, moving over from QNibble 1 |
| `internal/eggs` | 17 | `pg_stat_coffee` recognised and not recognised, and its result |
| `internal/locktree` | 16 | a real lock chain (root, waiters, order, summary, labels, detail), a deadlock, locks in plain words |
| `internal/nibbler` | 6 | every frame and mood at the right size, the meal, the moods' durations |
| `internal/params` | 17 | `{name}` parameters: literals, identifiers, NULL, not in literals/comments/dollar quotes, injection quoted, errors |
| `internal/pg` | 9 | booleans in cells, the quoted connection string, the password hidden |
| `internal/plan` | 18 | estimated, analyzed, nested and disk-sort plans: shares, findings, advice; parse errors; filter columns (1 spec only prints, with `DUMP=1`) |
| `internal/pulse` | 19 | rates between samples, tile levels, a standby, the history, number formats, every tile opens a built-in query |
| `internal/querylib` | 53 | editing the tree (add, rename, move, delete), saving with a backup, a change on disk, detail queries, the built-in library (53 queries, rules, look further), QNibble 1 files, finding a query, heatmap fields; internal numbers (from 1000, text ids, duplicates, next_id, copies, deleted numbers, the built-in 1–999); the status, min_version and see fields |
| `internal/status` | 10 | status rules: the column by name or position, thresholds, rows, OK and Info, the JSON form; an empty rule is Info; statuses |
| `internal/report` | 43 | the built-in reports (chapters, every query in the library and able to run, look further); building a report from the libraries (own first, title, show, rows, status of an entry, removed queries, parameters); rules; a full run with a fake database, the HTML (escaped, subtitle, introductions, line chart and heatmap, table or chart only, rows shown but all rated, "For information", "1 warning"); a cancelled run; the report file (empty, saved, .bak, changed on disk, which reports use a query, refused files) |
| `internal/resultset` | 30 | cells and CSV, chart series, summaries, sorting, TSV/JSON/Excel export, Excel column names, a subset |
| `internal/sqlfmt` | 98 | every shipped query (the built-in library) formats the same twice; layout; literals and comments kept; odd input; `Same`; SELECT column names; `$1` parameters |
| `internal/sqlguard` | 38 | read or write for 35 statements (comments, literals, dollar quotes, side-effect functions); statement counting |
| `internal/treemap` | 36 | squarified layout (areas, no overlap, inside, square enough); grouping and the smaller tables; colours by dead rows; words; the schema selector; the table panel |

## Using the window

1. **Connect.** At start-up the connection form opens (host, port, database, user,
   password, SSL mode). *Not now* keeps the window open to browse queries.
   The last connection (without password) is filled in next time.
2. **Pick a query** in the tree. With *Run on click* ticked (the default, as in
   version 1) a read-only query runs at once; otherwise press **Run**.
3. **Data** tab: the result. **Chart** tab: the chart. **History** tab: what you ran.
4. **Health report…** picks a report, writes it as HTML and opens it in the browser.

Menus: *File* (open or reload the query file; the data folder; settings),
*Database*, *Query* (run, explain, stop, export), *Report*, *Help*.

## The query file

The format of version 1 with optional fields added, inside an object that remembers the
highest internal query number handed out (a plain list, as in version 1, is read too):

```json
{ "next_id": 1001, "queries": [
  { "name": "Activity", "children": [
      { "name": "Connections per state",
        "query_id": 1000,
        "description": "Shown above the SQL in the SQL tab.",
        "sql": "select state, count(*) from pg_stat_activity group by 1",
        "graph": "pie", "labelcol": 0, "valcol": 1 }
  ]}
]}
```

| Field | Meaning |
|---|---|
| `name` | Shown in the tree. Folders have `children`, queries have `sql`. |
| `sql` | One statement or a script. A script shows the last result with rows. |
| `graph` | `none`, `bar`, `line`, `pie` or `heatmap` (opens the Chart tab after running). |
| `labelcol`, `valcol` | Column numbers (from 0) for the chart labels and values; for a heatmap `labelcol` gives the rows. |
| `colcol` | Heatmap only: the column number of the heatmap columns. |
| `color` | Bar, line, heatmap: `blue` (default), `orange`, `green`, `red`, `purple`, `teal`, `ochre`, `pink`, `slate` or `brown`. |
| `type`, `description` | Free text, shown above the SQL. |
| `status` | The traffic light of the result: `{"column": "dead_pct", "warn_above": 20, "crit_above": 50, "message": "advice"}`. Also `warn_below` / `crit_below`, `warn_equals` / `crit_equals` (text), `warn_if_rows` / `crit_if_rows`, `warn_above_rows`. Shown in the status bar after running; reports and the Advisor use it. Set it in the edit dialog under *Status*. |
| `min_version` | The query needs at least this PostgreSQL version (`server_version_num`, e.g. `150000`). |
| `see` | The internal number of a broader query to look further (chosen by name in the edit dialog). |
| `query_id` | An internal number, never shown: reports refer to queries by it. Built-in queries have fixed numbers 1–999, own queries get numbers from 1000. QNibbler assigns them; a number never changes and is never handed out twice. On loading, missing numbers are filled in and duplicates and QNibble 1 text ids (`"M-1"`) repaired, written on the next save. |

### Master-detail (drill-down)

A query can have a **detail query**: after the query ran, clicking any cell of a row
runs the detail with the values of that row, and its result appears in a second grid
below the first.

```json
{ "name": "Roles and their tables",
  "sql": "select rolname as role, rolcanlogin from pg_roles",
  "detail": {
    "name": "Tables owned by {role}",
    "sql": "select schemaname, tablename from pg_tables where tableowner = {role}"
  }
}
```

| Placeholder | Becomes |
|---|---|
| `{column}` | the value of that column in the clicked row, as a quoted SQL value (`'robert'`, `'16384'`), or `NULL` |
| `{column:ident}` | the value as a quoted name, e.g. `select count(*) from {schemaname:ident}.{tablename:ident}` |

Values are always quoted, never pasted in as loose text, so a value can never change
the query. Placeholders inside strings and comments, and braces that are not a name
(such as the array literal `'{1,2}'`), are left alone. The detail's `name` can use the
same placeholders as plain text, for the title above the second grid. A detail query
that could change something is not run on a click. The starter library has two
examples: *Security / Roles and their tables* and *Storage / Tables and their indexes*.
In the edit dialog (pencil) the detail is in *Detail name* and *Detail SQL*.

Problems (a query without SQL, two queries with the same name in one folder,
an unknown graph type) don't stop loading: *File > Reload query file* lists them.

### Built-in queries

On top of your own library the tree has a read-only branch **Built-in** (in italics) with the
queries that come with this version of QNibbler; it is updated with every new version.
To change one, there are two ways:

- open it and use **Save to library…** in the SQL tab: the copy goes among your own
  queries;
- or copy its SQL in the SQL tab (**Copy**) and make a new query with **+ Query** under
  the tree, in the folder of your choice.

### Editing the query tree in the window

Under the tree: **+ Query**, **+ Folder**, **Edit** (pencil), **Delete** (bin) and
**▲ ▼** (move within the folder). A new item goes into the selected folder, or
right after the selected query. *Edit* changes every field, including the folder
(to move a query or a whole folder elsewhere) and the chart settings.
In the SQL tab, **Save to library…** stores the SQL of the editor, with the chart
chosen in the Chart tab, as a new query or into the query it came from.

Every change is written to the query file at once:
- the first change of a session first copies the file to `queries.json.bak`;
- the file is written via a temporary file, never half;
- if another program changed the file since QNibbler loaded it, QNibbler asks
  before overwriting it.

The built-in starter library cannot be changed: the first edit saves it as
`queries.json` in the data folder, and QNibbler uses that file from then on.
Two users changing the library at the same time: whoever saves second is asked
before overwriting the other's change.

## Data folder

The query library (`queries.json`) and your own reports (`reports.json`)
belong to the computer, not to one user: every user of QNibbler on a computer works
with the same queries (they never contain passwords; each user keeps his own
`.pgpass` and his own settings). They are in one shared data folder per computer:

| System | Data folder |
|---|---|
| macOS | `/Users/Shared/QNibbler` |
| Windows | `C:\ProgramData\QNibbler` (`%ProgramData%`; a hidden folder in Explorer) |
| Linux | `/var/lib/qnibbler` |

- QNibbler creates the folder where the system allows it (macOS, Windows).
- **Linux: `sudo ./install.sh`** installs in `/usr/local` and creates `/var/lib/qnibbler`.
  The user who runs sudo becomes the owner and **his primary group the group** of the
  folder (mode 2775 with setgid, so new files get that group; with `setfacl` also a
  default ACL). Every member of that group can use and change the query library; add
  users with `usermod -aG <group> <user>`. An existing folder is left as it is.
  Without sudo, `install.sh` installs in `~/.local` for one user.
- **Write access is otherwise up to the customer**: QNibbler never changes the rights of
  existing files. In the shared folder it creates files as 664 and uses umask 002 for
  itself (Linux, macOS), so its own files stay group-writable whatever the login umask.
  On Windows, give the users *Modify* on `C:\ProgramData\QNibbler` (by default a file made
  by one user can only be read by the others).
- When the shared folder cannot be used (Linux without the folder, no write access),
  `QNibbler` in the user's home folder is used, and QNibbler says why and what to do.
- **Development and USB stick**: started from a folder that already has a `queries.json`,
  that folder is used.
- **From an earlier version**: when your settings point to a query file elsewhere (e.g.
  `~/queries.json`), QNibbler offers once to copy it into the shared folder; the original
  stays where it is. *Keep it where it is* keeps using your own file.
- *File > Open data folder* opens it; *Help > About* shows which folder and files are used.
  *Settings > Query file* can still point to another file (empty = the shared one).

## Reports

A report is a list of chapters with queries from the query library. QNibbler has two
built-in reports, read-only: **Health report** (the full check-up: database
information, settings, storage, security, performance, vacuum, replication and WAL)
and **Quick check** (server, activity, maintenance and WAL: what hurts soonest).

**Report › Report builder…** makes your own: *Duplicate* a built-in report or start
with *New*; add chapters; *Add queries…* (tick them, search on words of the name,
folder or description); move them with ↑ ↓ (also into the chapter before or after).
Select a query for how the report shows it:

- **Show**: table, chart or both (both is the default when the query has a chart);
- **Rows**: the most rows shown (empty = all); the status still looks at every row;
- **Title**: instead of the query's name;
- **Status**: the query's own rule, or an own rule in this report only (it starts as
  a copy of the query's rule; the columns are offered as in the edit dialog).

*Show in main window* opens and runs the query there; queries are changed in the main
window, not in the builder. Select the report itself for its title, subtitle and introduction, a chapter for its
title and introduction. *Run report…* opens *Report › Health report…* with this report.

The reports are saved in `reports.json` in the data folder (shared like the query
library, with a `.bak` of the file as it was before your first change in a session):

```json
{ "reports": [
  { "title": "Weekly check – Acme", "subtitle": "Production", "intro": "…",
    "chapters": [
      { "title": "Vacuum", "intro": "",
        "queries": [
          { "query": 46 },
          { "query": 1004, "show": "table", "rows": 20, "title": "Tables with dead rows",
            "status": { "column": "dead_pct", "warn_above": 10 } } ] } ] } ] }
```

`query` is the internal number of a query (`query_id` in the query file): QNibbler
looks in your own library first, then in the built-in one. A query that was deleted
shows as *A query of this chapter is no longer in the library*; deleting a query that
a report uses names those reports first. Queries with `{name}` parameters need a row of
a master query and cannot run in a report. The status rules are those of the query
file (see `status` above); a query without a rule is *Info*. A report in which no query
has a rule says *For information* at the top instead of a verdict. `min_version` of a query
skips it on older servers.

Earlier versions had *File > Edit report checks…* and a `report-checks.json`; since
2.10.0 reports are built from the query library and that file is no longer read.

## Settings

Personal settings: `config.json` in the user's settings folder (macOS `~/Library/Application Support/QNibbler/`,
Windows `%AppData%\QNibbler\`, Linux `~/.config/QNibbler/`). *File > Settings…* edits it.

| Key | Default | |
|---|---|---|
| `QueryFile` | empty | query tree; empty = `queries.json` in the data folder |
| `DefaultReport` | `~/QNibbler-report.html` | report file name offered |
| `LastReport` | | the report generated last, picked again in *Health report…* |
| `MaxRows` | 5000 | rows kept in the grid |
| `StatementTimeoutSeconds` | 120 | server-side timeout, 0 = none |
| `AllowWrites` | false | start sessions writable |
| `AutoRun` | true | run a read-only query when clicked in the tree |
| `LastConnection` | | host, port, user, database, SSL mode (no password) |

## Versioning

The version is in `build/VERSION`; the packages and the About box take it from there.
Every change starts by raising it, once per round of changes, and adding a line to
`CHANGELOG.md`:

- **2.0.x**: fixes that change nothing for the user;
- **2.x.0**: new features or visible changes;
- **x.0.0**: changes that break compatibility (e.g. another query file format).

A released version is frozen: its packages and its tag (`v2.0.0`) are never rebuilt
with other code. `go run .` shows the version with "(dev build)".

## Project layout

```
main.go, version.go         start-up, version, icon
ui*.go, sqlentry.go         the window (Fyne)
internal/pg                 connection, running SQL, cancelling, errors (pgx/pgconn)
internal/resultset          a result as text: sorting, chart series, CSV/TSV/JSON/XLSX export
internal/sqlguard           does SQL only read? (comments, strings, $$ aware)
internal/pulse              Server pulse: the sampling query, rates, history, thresholds
internal/locktree           Lock tree: who blocks whom, roots, deadlocks, lock words
internal/treemap            Storage treemap: table sizes, grouping, squarified layout
internal/plan               EXPLAIN (FORMAT JSON): steps, shares, findings, text
internal/nibbler            the Nibbler: About animation and status bar mascot
internal/sqlfmt             SQL layout (Format button); checks the query stays the same
internal/querylib           query tree + starter.json
internal/report             reports (reports.json, built-in templates.json): build, run, HTML + SVG
internal/chart              colours, axis scales, donut raster, heatmap grid
internal/status             status rules (warn / critical) and their outcome
internal/config             config.json (personal settings)
internal/datadir            the shared data folder per computer
build/package.sh, VERSION   packages for macOS, Windows, Linux; the version
CHANGELOG.md                what changed per version
TODO.md                     ideas agreed for later, and ideas decided against
```

Everything under `internal/` except `pg` uses only the Go standard library; every
package has Ginkgo specs (see Tests).

---
Nibble-IT · www.nibble-it.nl · code with love by Robert de Laat
