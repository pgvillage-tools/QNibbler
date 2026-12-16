# QNibbler 2 – Nibble-IT PostgreSQL Database Browser

QNibbler is a desktop tool for DBAs: a tree of ready-made queries on the left, the
result as a sortable grid and as a chart on the right, and a one-click **health report**
of the whole server as a single HTML file. It runs on macOS, Windows and Linux (Fyne
GUI, pgx driver). **QNReporter** writes the same reports from the command line, on
servers without a desktop.

This README is for building and maintaining QNibbler. **For using it, see the user
manual, [`docs/MANUAL.md`](docs/MANUAL.md)**; the packages ship it as a page, opened with
*Help › User manual*. What changed per version is in [`CHANGELOG.md`](CHANGELOG.md).

## Documentation

Everything in `docs/` ships with QNibbler: `build/package.sh` copies the folder into
every package, and every `.md` in it also becomes a readable `.html` page (the look of
the reports, the logo inside the page, a list of the chapters, light and dark mode,
print layout; nothing from the internet). A file added to `docs/` ships by itself.

| Package | Where the folder goes | Why |
|---|---|---|
| macOS | inside the app: `QNibbler.app/Contents/Resources/docs` | it moves along when the app is dragged to Applications |
| Windows | next to `QNibbler.exe`: `QNibbler/docs` | |
| Linux | next to the program, and `install.sh` copies it to `<prefix>/share/doc/qnibbler` | |

*Help › User manual* opens `MANUAL.html`; *Help › Keyboard and tips* opens
`MANUAL-keyboard-and-tips.html`, a small page that jumps to that chapter (a program
opening a local file often loses the `#chapter` of the link). The program looks for the
folder from its own place (`ui_manual.go`). `build/mkdocs` makes the folder; it uses
`internal/mdhtml`, a small Markdown converter for what the manual uses (headings,
paragraphs, lists, tables, code, bold, italic, links), standard library only:

```sh
go run ./build/mkdocs -logo internal/report/nibble-logo.png -jump keyboard-and-tips docs /tmp/docs
```

`-jump` names the chapters that get a page of their own; a chapter that no longer exists
stops the build. When renaming *Keyboard and tips*, change `tipsID` in `ui_manual.go`
and the `-jump` in `build/package.sh` too (a spec checks they agree).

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
(`go.mod`: Ginkgo v2.35.0, Gomega v1.44.0, as in pgdemo). 585 specs in 21 packages;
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
| QNibbler (main) | 65 | the user manual found from the program (inside the macOS app, next to the program, where install.sh puts it, not found) and the chapter Keyboard and tips in the manual and the build; result filters (only / hide a value or NULL, OR within a column, AND across columns, labels); the pid column; the Cancel/Terminate confirmation; the status rule in the edit dialog (read and built back, refusals, versions, warning and critical in the right order, in words, the summary next to *Report settings…*); the traffic light in the status bar; the Report builder (tree ids, labels, search, counting in words, the first line of the advice, the title of a copy, an own rule copied from the query, rules compared); the delete warning for queries in a report; the Advisor (own and built-in rules, each SQL once, look further); what an export left out |
| `cmd/qnreporter` | 12 | QNReporter: a built-in report and an exported file run read-only, the HTML and the line on the screen, the output name ({host} {db} {date} {time} {report}, the local socket), exit codes, --list without connecting, wrong options, no connection, --version and --help |
| `internal/chart` | 35 | axis scales and ticks; number formats; pie slices and the donut; the heatmap grid (order, numeric sort, empty cells, sums, limits), its colour and text colour; the colour names; the 0–100 axis of percentage columns |
| `internal/config` | 6 | a QNibble 1 settings file, the defaults, no password written, the copy from the old app folder |
| `internal/connlist` | 11 | saved connections: names, find by place, replace, colours, the file without password and with its rights |
| `internal/datadir` | 13 | the shared data folder per system, the order of finding it, the fallback with a warning, copying, moving over from QNibble 1 |
| `internal/eggs` | 17 | `pg_stat_coffee` recognised and not recognised, and its result |
| `internal/locktree` | 16 | a real lock chain (root, waiters, order, summary, labels, detail), a deadlock, locks in plain words |
| `internal/mdhtml` | 23 | Markdown to HTML: heading ids as GitHub makes them, paragraphs, lists, tables (a `|` inside code), code blocks, bold, italic, links, everything else escaped; the page (title, logo inside, chapters, nothing from the internet); the jump page; the documentation folder (every file, a page per .md, hidden files left out, readable by all, a jump to a missing chapter refused); the shipped manual |
| `internal/nibbler` | 6 | every frame and mood at the right size, the meal, the moods' durations |
| `internal/params` | 17 | `{name}` parameters: literals, identifiers, NULL, not in literals/comments/dollar quotes, injection quoted, errors |
| `internal/pg` | 9 | booleans in cells, the quoted connection string, the password hidden |
| `internal/plan` | 18 | estimated, analyzed, nested and disk-sort plans: shares, findings, advice; parse errors; filter columns (1 spec only prints, with `DUMP=1`) |
| `internal/pulse` | 19 | rates between samples, tile levels, a standby, the history, number formats, every tile opens a built-in query |
| `internal/querylib` | 53 | editing the tree (add, rename, move, delete), saving with a backup, a change on disk, detail queries, the built-in library (53 queries, rules, look further), QNibble 1 files, finding a query, heatmap fields; internal numbers (from 1000, text ids, duplicates, next_id, copies, deleted numbers, the built-in 1–999); the status, min_version and see fields |
| `internal/status` | 10 | status rules: the column by name or position, thresholds, rows, OK and Info, the JSON form; an empty rule is Info; statuses |
| `internal/report` | 53 | the built-in reports (chapters, every query in the library and able to run, look further); building a report from the libraries (own first, title, show, rows, status of an entry, removed queries, parameters); rules; a full run with a fake database, the HTML (escaped, subtitle, introductions, line chart and heatmap, table or chart only, rows shown but all rated, "For information", "1 warning", the logo inside the report); the `.qnr` report file (the same report as from the library, numbers of the file, a query used twice copied once, look further along, left out: parameters and removed queries, refused files); a cancelled run; the report file (empty, saved, .bak, changed on disk, which reports use a query, refused files) |
| `internal/resultset` | 30 | cells and CSV, chart series, summaries, sorting, TSV/JSON/Excel export, Excel column names, a subset |
| `internal/sqlfmt` | 98 | every shipped query (the built-in library) formats the same twice; layout; literals and comments kept; odd input; `Same`; SELECT column names; `$1` parameters |
| `internal/sqlguard` | 38 | read or write for 35 statements (comments, literals, dollar quotes, side-effect functions); statement counting |
| `internal/treemap` | 36 | squarified layout (areas, no overlap, inside, square enough); grouping and the smaller tables; colours by dead rows; words; the schema selector; the table panel |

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
| `status` | The traffic light of the result: `{"column": "dead_pct", "warn_above": 20, "crit_above": 50, "message": "advice"}`. Also `warn_below` / `crit_below`, `warn_equals` / `crit_equals` (text), `warn_if_rows` / `crit_if_rows`, `warn_above_rows`. Shown in the status bar after running; reports and the Advisor use it. Set it in the edit dialog with *Report settings…* (with the advice, *From version* and *Look further*). |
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

Every change in the window is written to the query file at once: the first change of a
session first copies the file to `queries.json.bak`; the file is written via a temporary
file, never half; if another program changed the file since QNibbler loaded it, QNibbler
asks before overwriting it. The built-in library cannot be changed: the first edit saves
it as `queries.json` in the data folder.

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

A report is a list of chapters with queries from the query library. The built-in reports
(*Health report*, *Quick check*) are in `internal/report/templates.json`; the user's own
are made in the Report builder (see the manual) and kept in `reports.json` in the data
folder (shared like the query library, with a `.bak` of the file as it was before your
first change in a session):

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

### Exporting a report for QNReporter (`.qnr`)

`reports.json` points to the numbers of *this* library; they differ from computer to
computer, so the file is not for taking elsewhere. **Export…** in the Report builder
(also for the built-in reports) writes one `.qnr` file: the report together with a copy
of every query it uses and of their *look further* queries. The queries are numbered
1, 2, 3 … inside the file only, and `from` says where each came from (for reading; it is
never looked up). The file is a snapshot: change a query, export again.

```json
{ "format": "qnr", "version": 1, "generator": "QNibbler 2.12.0", "exported": "2026-12-15T09:30:00+01:00",
  "report":  { "title": "Health report", "chapters": [ { "title": "Database information",
               "queries": [ { "query": 1 }, { "query": 2 } ] } ] },
  "queries": [ { "id": 1, "from": "Overview / Server version and uptime",
                 "name": "Server version and uptime", "sql": "select version() …" } ] }
```

Queries with `{name}` parameters, or no longer in the library, are left out of the file
(the export lists them).

### QNReporter: reports from the command line

For weekly reports on servers without a desktop, **QNReporter** runs a `.qnr` file (or a
built-in report) against one database, read-only, and writes the same HTML report:

```sh
QNReporter --file weekly.qnr --host db1 --db sales --user monitor --out /var/reports/{host}-{db}-{date}.html
```

The connection is as with psql (`--host --port --db --user --sslmode`, or the `PG*`
variables and `PGSERVICE`); the password only from `~/.pgpass` or `PGPASSWORD`. Exit code
0 (OK), 1 (warnings or failed checks), 2 (critical), 3 (no report). It is a separate,
pure Go program (`cmd/qnreporter`, about 10 MB, no dependencies) with its own packages
for Linux amd64 and arm64, Windows and macOS; `cmd/qnreporter/README.md` (also in the
packages) has all options and examples for cron and a systemd timer.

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
cmd/qnreporter              QNReporter: reports from the command line (pure Go, no window)
internal/pg                 connection, running SQL, cancelling, errors (pgx/pgconn)
internal/resultset          a result as text: sorting, chart series, CSV/TSV/JSON/XLSX export
internal/sqlguard           does SQL only read? (comments, strings, $$ aware)
internal/pulse              Server pulse: the sampling query, rates, history, thresholds
internal/locktree           Lock tree: who blocks whom, roots, deadlocks, lock words
internal/treemap            Storage treemap: table sizes, grouping, squarified layout
internal/plan               EXPLAIN (FORMAT JSON): steps, shares, findings, text
internal/mdhtml             Markdown to HTML for the shipped documentation (user manual)
internal/nibbler            the Nibbler: About animation and status bar mascot
internal/sqlfmt             SQL layout (Format button); checks the query stays the same
internal/querylib           query tree + starter.json
internal/report             reports (reports.json, built-in templates.json, .qnr export): build, run, HTML + SVG
internal/chart              colours, axis scales, donut raster, heatmap grid
internal/status             status rules (warn / critical) and their outcome
internal/config             config.json (personal settings)
internal/datadir            the shared data folder per computer
build/package.sh, VERSION   packages for macOS, Windows, Linux and QNReporter; the version
build/mkdocs                the documentation folder of a package, from docs/
docs/                       shipped with every package: the user manual (MANUAL.md), a sample report
CHANGELOG.md                what changed per version
TODO.md                     ideas agreed for later, and ideas decided against
```

Everything under `internal/` except `pg` uses only the Go standard library; every
package has Ginkgo specs (see Tests).

---
Nibble-IT · www.nibble-it.nl · code with love by Robert de Laat
