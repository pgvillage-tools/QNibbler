# Changelog

Every version of QNibbler. The version number is in `build/VERSION` (see
*Versioning* in the README); a new version starts with a line here.

## 2.16.0 – 2026-12-22

**Queries**

- **Values asked when a query runs** (TODO 5): a `{name}` in a query's own SQL is asked
  for in a small box when it runs, and a part in **double brackets** is optional: used
  when its value is given, left out whole when it is empty.
  `[[and usename = {username}]]`. Values are quoted as in detail queries. Enter runs,
  Esc cancels; the last values are kept per query for the session; Refresh repeats the
  SQL as it ran, History keeps it. PostgreSQL's own brackets and brackets in strings or
  comments are left alone; Format puts each part on a line of its own. Nothing new in the
  query file; all of it is in `internal/optsql` and `ui_optsql.go`, so it can be taken out
  without a trace.
- New built-in demo query *Sessions, filter by user or database* (QNibbler demo).
- Queries with `{name}` are now described as "asks for values" (Add queries…, the Report
  builder, the report) instead of "needs a master row": they still cannot run in a
  report.

**Sample report**

- Made by 2.16.0, from a fresh test database.

## 2.15.0 – 2026-12-22

**Charts**

- A heatmap in the **wide form** (TODO 3): a result that already is the grid, one column
  per value across (as `crosstab()` or `count(*) filter (where …) as …` give it), is shown
  as a heatmap without rewriting the query. In the Chart tab and the edit dialog a heatmap
  has *Long* (rows, columns, value) or *Wide*: only the column for the rows is picked,
  every number column becomes a heatmap column in the order of the SQL, text columns are
  left out. The legend, pointing at a cell and empty cells work as for the long form, also
  in reports and in a `.qnr` file. In the query file `"heat_layout": "wide"`; older files
  stay long.
- New built-in demo query *Sessions per database and state* (QNibbler demo), a wide
  heatmap of client sessions per database and state.
- The demo *Random week, one column per day* is now a heatmap in the wide form, next to
  *Random week as a heatmap* in the long form: the same week, both forms.

**Storage**

- **Colour by index share** (TODO 2): *Colour by* in the Storage window colours the
  tables by dead rows (as before) or by the share of their size taken by indexes. Orange
  from 50 %, red from 75 %; tables under 8 MB stay green, so small tables with a few
  indexes do not light up. The legend shows the limits, the schema selector counts the
  orange and red tables of the colouring, the line under the mouse and the information
  panel of a table give the share.
- *File › Settings…* has a Storage part: the colouring the window opens with (default dead
  rows) and the limits of the index share, checked on saving (1–99 %, warning below
  critical, size 0 MB or more). The limits of dead rows stay fixed (10 % and 20 %, from
  1,000 dead rows), as in the health report.

**Reports**

- **Import…** in the Report builder (TODO 4), a convenience next to Export for
  QNReporter: a `.qnr` file becomes a report here (" (2)" when the title exists), its
  queries copied with new numbers into a folder named after the report, *Imported ·
  <title>*. Keep, move or delete them as you like. A summary says what came in.
- **QNReporter `--summary FILE`** (`-` for the standard output): the result as JSON for a
  monitoring system: report, host, database, time, overall status, exit code, counts
  (critical, warning, failed, ok, info, skipped), the findings worst first and the path
  of the HTML. Also written when there is no report (exit 3), with the error. With `-`
  the line on the screen goes to the standard error.

**Report builder**

- **Add queries… as a tree** (TODO 1): the built-in queries and yours as in the main
  window, folders closed. Clicking a name opens a folder; only the box ticks. Ticking a
  folder adds all its queries, subfolders included, except the greyed ones that need a
  master row; a partly ticked folder says "(3 of 5)". The search shows the matching
  queries and opens their folders, and ticks stay. *Select none*. The queries are added
  in the order of the tree, and the status line says what was added and what skipped.
- The summary of an import wraps as one paragraph (it had line breaks of its own).

**Sample report**

- Made by 2.15.0, from a fresh test database.

## 2.14.0 – 2026-12-21

**Reports**

- A heatmap in a report has a legend, as in QNibbler's Chart tab: the lowest value, the
  colour strip, the highest value, and an empty box for "no value". Light and dark cells
  can be read without pointing at them, also on paper. A narrow heatmap is made wide
  enough for its legend. (TODO 1)

- The chapter list at the top of a report: both columns start at the same height (the
  first column started a few pixels lower), as in the manual.

**Sample report**

- `docs/sample-report.html`, shipped since 2.13.0, was stale: made by QNibble 2.0.0 on
  2026-11-19, and it loaded the logo from the internet. It is now the built-in Health
  report made by 2.14.0, from a test database, with everything inside the page.
- From now on it is made fresh with every version, and two specs guard it: the sample
  must be made by the version in `build/VERSION`, and no file in `docs/` may load
  anything from the internet.

**Windows without OpenGL (virtual desktops)** (TODO 13–15)

- Found on an Omnissa Horizon desktop without 3D graphics: QNibbler could not make its
  window, said nothing and kept running invisibly, one process per start. Now it checks
  OpenGL before opening its window (`internal/glcheck`: a hidden window, a context, the
  version) and, below 2.1, shows a Windows message box with what it found, why, and the
  two ways out, and stops.
- Mesa's software OpenGL next to `QNibbler.exe` (`opengl32.dll` and `libgallium_wgl.dll`)
  now works without more: QNibbler chooses Mesa's llvmpipe driver itself, because the
  default driver (d3d12) opens the window and crashes within half a second on a desktop
  without a graphics card. A `GALLIUM_DRIVER` set by the user is kept.
- The manual has a section *Virtual desktops without 3D graphics*: how to check, and the
  two ways out (3D rendering switched on by the administrator; Mesa next to the exe).

**Query library** (TODO 16)

- A new library of your own starts empty. With no `queries.json` yet, the first change
  (e.g. *+ Folder*) saved the whole starter library as your own file and added the change
  to it: 53 copies that never get updated, next to the Built-in branch. Now the file holds
  only what you add, and the dialog says the built-in queries stay in the Built-in
  branch. The tree shows the Built-in branch from the first start.
- Tab moves on to the next field in the multi-line text fields too (Description, the
  advice of *Report settings…*, the introductions in the Report builder): it used to type
  a tab character there on Windows (not on macOS), so tabbing through the edit dialog
  left `"description": "\t\t"` in the file. The SQL boxes keep Tab for indentation. A
  description of only spaces, tabs or empty lines is saved and read as none, also from
  older files.

Tests: 602 specs in 22 packages (17 new: the heatmap legend and its width; nothing in
docs/ from the internet; the sample report of this version; reading the OpenGL version,
2.1 or newer, the message, nothing done on macOS and Linux; a new library: empty, a first
folder saved alone, numbers from 1000; a description of only tabs read as none).

## 2.13.0 – 2026-12-16

**User manual**

- A new user manual, `docs/MANUAL.md`: short, for users only (getting started, the
  window, running queries, results, charts, the query library, tools, reports, data
  folder and settings, keyboard and tips).
- It ships with every package as a readable page, with the logo and a list of chapters,
  offline: on macOS inside `QNibbler.app` (so it moves along to Applications), on
  Windows next to `QNibbler.exe`, on Linux `install.sh` puts it in
  `share/doc/qnibbler`.
- **Help › User manual** opens it in the browser; **Help › Keyboard and tips** opens it at
  that chapter. The old tips window is gone: its text was centred, broke lines in the
  middle of sentences and ran off the screen under its OK button.
- Everything in `docs/` ships from now on, every `.md` also as a page (`build/mkdocs`):
  the sample report is in the packages too. `FIRST_START.txt` points to the manual; on
  macOS it is next to the app.
- The manual page keeps short code on one line (`usermod -aG <group> <user>` broke in
  two), and the two columns of the chapter list start at the same height.
- The README is for developers now (building, tests, file formats, the data folder,
  project layout) and no longer in the packages.

**Built-in library**

- The descriptions no longer name QNibbler where QNReporter runs the same query too:
  *Settings changed from default* leaves out "the settings made by the session running
  the query itself", *Locks per mode* "the session running the query".
- *pg_hba.conf rules* has a real description: what the rules are, when it warns, what
  the column error means and who may read it (it only said "Needs superuser").

**QNReporter**

- Its README says that a `.qnr` file is a snapshot: after changing a query in QNibbler,
  export the report again and copy the new file to the server.

**Packages**

- The macOS app needs macOS 13 (Ventura) or later, and says so: the Go version it is built
  with needs it, but the app still claimed to run from macOS 11, where it would have
  started and failed instead of being refused by macOS.

**Tests**

- The QNReporter spec for a failed connection expected "cannot connect to db1"; with the
  real driver the message is "robert@db1:5432/sales", the user and port filled in as psql
  does. The spec now accepts both (QNReporter itself was right; wrong since 2.12.0).

Tests: 585 specs in 21 packages (29 new: Markdown to HTML and the documentation folder;
finding the manual from the program).

## 2.12.0 – 2026-12-15

**Reports**

- The Nibble logo is built into QNibbler and written into every report (as a data URI),
  instead of being fetched from nibble-it.nl each time a report is opened. A report now
  works offline and on closed networks, makes no request to the internet, and looks the
  same in years to come. The logo cannot be changed; it still links to nibble-it.nl.
- **Export…** in the Report builder, for every report including the built-in ones:
  one `.qnr` file with the report and a copy of every query it uses (and their look
  further queries), numbered 1, 2, 3 … inside the file. The numbers of a library differ
  per computer, so `reports.json` cannot be taken elsewhere; a `.qnr` can. It is meant for
  QNReporter, the report generator for servers (below). Queries with `{name}`
  parameters or no longer in the library are left out and listed.

**QNReporter**

- A new program for weekly reports on servers without a desktop: it runs a `.qnr` file
  or a built-in report against one database and writes the same HTML report.
  `--host --port --db --user --sslmode` or the `PG*` variables and `PGSERVICE`, as psql;
  the password only from `~/.pgpass` or `PGPASSWORD`. Always read-only, a statement
  timeout (`--timeout`, default 120 s), `--out` with `{host} {db} {date} {time} {report}`,
  one line on the screen, exit code 0 / 1 / 2 / 3 (OK, warnings or failed checks,
  critical, no report), `--list` to see what a file holds.
- Pure Go (no window, no C): one file of about 10 MB that runs on any server. Own
  packages for Linux amd64 and arm64, Windows and macOS (`build/package.sh` target
  `reporter`, built by default), with a README with examples for cron and a systemd timer.
- A report says which program made it: QNibbler or QNReporter.
- `--list` says "1 chapter, 1 query", not "1 chapters, 1 queries".

**Packages**

- The README, the icon and the other documents in a package are readable by every user
  (`rw-r--r--`). They took the permissions of the disk they were built from; built from a
  USB stick that was `rwx------`, so after a root install into `/opt` other users could
  not read the README.
- Tests: 556 specs in 20 packages (23 new: the logo inside the report; the `.qnr` file;
  QNReporter).

## 2.11.0 – 2026-12-15

Review of the built-in query library: all 53 queries checked. Every query keeps its internal
number, so reports keep working.

**Overview**

- *Databases by size*: templates left out, each database measured once (and sorted by
  size in bytes, not by the size as text).
- *Connections per state*, *Connections per database* and *Connection usage* count
  client sessions only; the server's own processes (checkpointer, WAL writer, …) are no
  longer counted, so the connection warning no longer comes too early.
- *Settings changed from default*: QNibbler's own session settings (read-only,
  statement_timeout, application_name) are left out; values in readable units; a
  column `pending_restart`.
- *Key settings*: a column `pending_restart`.
- *All settings*: values in readable units, with their source.
- *Extensions installed*: a description, and a column `update_available`.

**Activity**

- *Long running queries (> 5 minutes)* and *(> 1 minute)* count client sessions only: a
  standby's replication connection showed as a query running for days, so every
  primary with a standby got a permanent warning in the Health report and Quick check.
  *(> 1 minute)* also leaves out idle-in-transaction sessions (they have their own
  queries) and shows what a query waits for.
- *Locks per mode* leaves out QNibbler's own locks.

**Maintenance**

- *Autovacuum per day* is now *Tables by day of their last autovacuum*: PostgreSQL keeps
  only the last autovacuum per table, so it never was a history per day.
- *Last autovacuum (summary)*: "First autovacuum" was the table vacuumed longest ago; the
  lines now say "Longest ago that a table was autovacuumed", "Most recent autovacuum"
  and "Tables never vacuumed".
- *Transaction ID wraparound*: a column `multixact_age`.
- *Tables without vacuum*: column names as in the other queries.
- *Dead rows (more than 1,000)*: the description said what the warning does, not what
  the query lists.

**Replication**

- *Standby servers*: a column `replay_behind`, how much WAL a standby still has to
  replay.
- *Replication slots*: a column `wal_status` (reserved, extended, unreserved, lost).

**Security**

- *Objects owned per role*: besides the total, tables, indexes, sequences and views.

**QNibbler demo**

- *Random week, one column per day* no longer draws a heatmap from the wrong columns; it
  is a plain table (a heatmap of the wide form is still on the TODO list).

**Edit dialog**

- The report fields (Status, Advice, From version, Look further) are in a popup of their
  own, *Report settings…*; the edit dialog shows a button with a one-line summary,
  e.g. "Warning above 75, critical above 90 (pct_used) · look further: …". OK keeps the
  changes for *Save*, Cancel puts back what was there. With the SQL box at 6 lines and
  the detail SQL at 4, the dialog fits in a smaller window. The popup is as high as
  its fields, with room for 5 lines of advice (in the Report builder too).
- A rule whose levels make no sense is refused: for "A value is above" the warning must be
  lower than the critical value (warning 5, critical 2 was accepted), for "A value is
  below" higher. Also in the Report builder's own rules.
- Tests: 533 specs (6 new: the summary, and the order of warning and critical).

**Descriptions** for the 12 queries that had none: Long running queries (> 1 minute),
Locks per mode, Largest indexes, Size per schema, Tablespaces, Vacuum and analyze
history, Tables by day of their last autovacuum, Standby servers, WAL archiver, Roles,
SSL usage of connections, Objects owned per role.

## 2.10.0 – 2026-12-14

Reports built from the query library, with a Report builder. Developed in two steps
(2.9.0 was never released on its own); both are in this release.

### Query library: numbers and status rules

- Internal query numbers: every query gets a number (`query_id`) that reports will use
  to find it. It is never shown in the app. Built-in queries have fixed numbers 1–999;
  own queries get numbers from 1000, assigned automatically when a query is made, saved
  to the library or copied (a copy of a built-in query becomes an own query). A number
  never changes (rename, move, new SQL) and is never handed out twice: the query file
  now remembers the highest number, as `{"next_id": …, "queries": [ … ]}` (the plain
  list of version 1 is still read). Loading fills in missing numbers and repairs
  duplicates and QNibble 1 text ids, written on the next save with the usual `.bak`.
- A query can carry a status rule: warn / critical when a value is above, below or
  equal to something, when there are rows, or more rows than a number, with advice.
  The rule names its column by name. Set it in the edit dialog under *Status*, with
  *Advice*, *From version* (the PostgreSQL version the query needs) and *Look further*
  (a broader query, chosen by name). After running such a query the status bar shows
  its traffic light in colour, e.g. "⚠ Warning: shop: cache_hit_pct = 85.1 (below 99)
  — advice", and the Nibbler is shocked by a critical one.
- The built-in library now holds the health checks too: 53 queries (was 38).
  - 17 checks that were the same as, or similar enough to, a library query are merged
    into it: the query got the check's rule. *Server version and uptime* got a
    `standby` column, *Extensions installed* an `owner` column, and *Cache hit ratio per
    database* now skips databases with fewer than 1,000 blocks read (no false alarm from
    a nearly empty database).
  - 15 new queries in the existing folders: Connection usage, Key settings, All
    settings, Extensions available (Overview); Long running queries (> 5 minutes),
    Idle in transaction (> 1 minute) (Activity); Tables per tablespace (Storage); Dead
    rows (more than 1,000), Autovacuum switched on?, Last autovacuum (summary), Tables
    without vacuum (Maintenance); WAL archiving failing? (Replication); Password
    encryption md5?, SSL on the server?, Superusers that can log in (Security).
  - 15 queries carry a status rule, 9 name a broader query to look further.
- Fixed (since 2.8.0): saving a query in the edit dialog lost its heatmap columns and its
  chart colour (*Save to library…* kept them).

### Reports and the Report builder

- Reports are now made from the queries of the library. A report is chapters of
  queries, named by their internal number; QNibbler looks in your own library first,
  then in the built-in one. Built in, read-only: **Health report** (the 7 chapters of
  the health report of 2.8.0, 31 queries) and **Quick check** (10 queries in 3
  chapters: server, activity, maintenance and WAL).
- **Report › Report builder…**: a window to make your own reports. New, Duplicate
  (also of a built-in report), Rename, Delete; chapters with a title and an
  introduction; *Add queries…* with tick boxes and a search; Remove; move up and down
  (also into the chapter before or after). Per query: show table, chart or both, the
  most rows shown, an own title, and the query's status rule or an own rule in this
  report only; *Show in main window* (queries are changed in the main window, not in
  the builder). A report has a title, a
  subtitle and an introduction. *Run report…* runs it. The reports are saved in
  `reports.json` in the data folder (shared, with a `.bak`, and a question before
  overwriting a change made elsewhere).
- *Report › Health report…* picks the report to generate (the last one is picked
  again).
- The HTML report shows the subtitle and the introductions, line charts and heatmaps
  (besides bars and donuts), the chart in the query's colour, only the table or only
  the chart when asked, at most the rows asked (the status still looks at every row),
  and with a warning the query to look further. A query that was deleted from the
  library shows as a failed check: "A query of this chapter is no longer in the
  library"; a query with `{name}` parameters cannot run in a report and says so.
- The **Advisor** runs every query with a status rule, yours and the built-in ones
  (the same SQL once); *Open* opens the query to look further, or the query itself.
- Deleting a query (or a folder) that a report uses names those reports first.
- A report in which no query has a status rule says "For information: 7 queries,
  none with a status rule" at the top, not "All checks passed"; and "1 warning"
  instead of "1 warnings".
- Charts of a percentage column (`pct`, `percent` or `%` in its name, values 0–100)
  have an axis up to 100, in the report and the Chart tab: 0% to wraparound no longer
  shows on an axis of 0 to 1.
- An empty status rule counts as no rule (Info), so "No status" as an own rule in a
  report switches a query's rule off there.
- Report builder: the column of an own status rule offers the query's columns, and
  an own rule starts as a copy of the query's rule; the Advice label follows its field.
  The edit dialog's kind of status box is wider ("A value is above" fits).
- The chart title in the Chart tab has the same indent as the text above it; counts
  say "1 value", "1 query", "1 chapter", "1 row" (Chart tab, tree, Report builder,
  report summary in the status bar).
- Report builder: typed values (titles, introductions, show, rows) are saved at once,
  and *Health report…* first saves what is still open in the builder, so a report run
  from the main window always has the latest settings.
- Advice is a field of three lines (edit dialog and builder); its line breaks are kept
  in the report and the Advisor (every line under the first, beside the arrow), and the
  status bar shows its first line.
- A table limited by *Rows* has the button "Show 67 of 400 rows" in the report (was
  "Show all 67 rows", which hid that there are more).
- Gone: *File › Edit report checks…*, the *Report checks* setting and the built-in
  check file; `report-checks.json` is no longer read. *Help › About* shows the report
  file and its number of reports.

### Tests and code

- Code: the status rules and statuses are a package of their own (`internal/status`),
  used by the query library and the health report.
- Tests: Ginkgo v2.35.0 with Gomega v1.44.0, as in pgdemo: all 92 tests became
  specs in 18 packages (a table row or a shipped query is a spec of its own),
  with the same checks. `go test ./...` runs them; `ginkgo -r -v` gives one line per
  spec. README: a new section *Tests* with what every package checks.
- Renamed for the Ginkgo/Gomega dot imports: `pg.Describe` → `pg.ExplainError`,
  `config.Default` → `config.Defaults`; in `internal/report` Ginkgo is imported as `g`
  (its `Report` type). No change in behaviour.
- Tests: 527 specs in all (the shipped SQL is now only the built-in library: 98 sqlfmt
  specs, was 130).

## 2.8.0 – 2026-12-01

- Heatmap: a new chart type next to bar, line and pie. It takes three columns of the
  result: the rows, the columns and the value (e.g. day, hour, count), and shows them
  as a grid in one colour, light for low and dark for high, with a legend from the
  lowest to the highest value. A combination that is not in the result stays empty
  (grey), so "no data" is not mistaken for 0. The numbers show in the cells when they
  fit; point at a cell to see its row, column and value. Rows and columns keep the
  order of the query (its order by); labels that are all numbers, such as hours, are
  sorted as numbers. A pair that comes more than once is added up. At most 50 columns
  and 100 rows; beyond that a message says what to do.
- Chart tab: the chart type Heatmap shows a third choice, Columns, and calls the first
  one Rows. The edit dialog does the same ("rows from", "columns from", "values from");
  the query file stores it as `"graph": "heatmap"` with `"colcol"` for the columns. An
  older QNibbler shows no chart for such a query.
- Chart colour per query: bar, line and heatmap charts get a *Colour* choice (with a
  swatch) in the Chart tab and the edit dialog, from the chart palette: Blue
  (Nibble-IT, the default), Orange, Green, Red, Purple, Teal, Ochre, Pink, Slate and
  Brown. The query file stores the name, e.g. `"color": "green"`; without it a chart is
  blue, so existing queries stay as they were, and an older QNibbler ignores it. A pie
  keeps its several colours.
- Storage treemap: zoomed into a schema, a click on a table opens a small information
  panel next to the mouse: size (table, indexes, TOAST), rows, dead rows, rows changed
  since the last analyze, the last vacuum, autovacuum, analyze and autoanalyze (with
  how often), sequential and index scans, and rows inserted, updated and deleted. A
  second click closes it. In "All schemas" a click still zooms into the schema. Times
  are shown as the server reports them (its time zone), the same for every user.
- Built-in library: a new folder *QNibbler demo* with two demo queries that need no
  tables: Random week, one column per day (12 rows × 7 days of random numbers, the wide
  form; its heatmap uses Mon as columns and Tue as values) and Random week as a heatmap
  (the same in three columns: the whole week as a heatmap).

## 2.7.0 – 2026-11-30

- Storage treemap: the tables of the database as blocks sized by their disk space
  (table, indexes and TOAST together), grouped per schema, in a separate window (the
  Storage button in the toolbar, or *Database › Storage treemap*). The colour is the
  share of dead rows, with the thresholds of the health report: green under 10 %,
  orange 10–20 %, red 20 % or more (only tables with over 1,000 dead rows light up);
  grey has no statistics yet. Point at a block for its sizes (table, indexes, TOAST),
  rows, dead rows and last vacuum. Shows the largest 100, 200 (default) or 500 tables,
  or all; the smaller tables of a schema are one grey block. The *Schema* selector in
  the top bar lists the schemas largest first with their size and number of orange
  and red tables, so a small schema is one pick away; clicking a schema (or its
  smaller tables) in the map zooms in as well, *All schemas* zooms out. The selector is
  as wide as its longest choice. Right-click a table: Copy name, Indexes of this table
  (runs a query for its indexes in the main window), zoom. Reads
  once and on Refresh, on its own read-only connection; closes when you disconnect or
  connect elsewhere.

## 2.6.0 – 2026-11-30

- Lock tree: who blocks whom, as a tree in a separate window (the Locks button in
  the toolbar, *Database › Lock tree*, or a click on the Waiting locks tile of the
  Server pulse). The root causes (sessions that block others and do not wait
  themselves) are on top in red, with the sessions they hold up below them; each line
  shows pid, user, state, duration and, for a waiting session, the lock in plain words
  (e.g. "waits 12 s for a row that another transaction changed"). A deadlock is marked. A
  summary line counts the chains, the sessions held up and the longest wait. Click a
  session to see its details in a grid under the tree (as View record: user, database,
  state, how long, the lock it waits for, who blocks it, the query); right-click for Explain query, Cancel query or Terminate
  session (they ask first, as in the grid). *As a table* opens *Activity › Blocked
  sessions* in the main window. Refreshes every 2, 5 or 10 seconds on its own
  read-only connection, with Pause; it closes when you disconnect or connect elsewhere.

## 2.5.0 – 2026-11-30

- Fixed: a left click on a grid cell did nothing (see 2.4.1, where this fix was
  released first).
- Explain query of a session: on a result with a pid column, "Explain query" in the
  right-click menu of a row opens the plan of that session's query in a window
  of its own, with the findings and advice of Visual Explain. The full query text is
  fetched from pg_stat_activity (results often show it shortened); it is only
  explained, never run; $1-style parameters of applications use GENERIC_PLAN
  (PostgreSQL 16 and later); a session in another database is explained over a short
  read-only connection to that database. A text the server shortened
  (track_activity_query_size) or one without rights is explained in a clear message.
  The window offers Copy query and To the SQL tab.
- The session buttons under the grid (Cancel query, Terminate session) are gone: the
  session actions are in the right-click menu of a row (Explain query, Cancel query,
  Terminate session), so the bar under the grid only holds Copy and Export….
- Edit dialog: the Detail SQL box shows 7 lines instead of 4.
- Built-in library: three new queries in Performance (now 36): Transactions per
  database (commits, rollbacks, rollback %), Most active tables (rows inserted,
  updated, deleted, HOT updated, read) and Temp files and deadlocks per database (with
  work_mem and deadlock_timeout). The Transactions/s, Rows/s and Temp files · deadlocks
  tiles of the Server pulse open them; a test checks that every tile leads to a query.
- Connect window in two panes: the saved connections as a list on the left (colour,
  name, "(production)" in bold), the connection details on the right. Clicking a saved
  connection fills the form and puts the cursor in Password; Save as… and Delete sit
  under the list. The divider can be moved; Enter in Password connects.
- Server pulse (toolbar "Pulse", Database menu): a separate window with nine live tiles,
  each a big number with a sparkline: connections (of max_connections), transactions/s,
  cache hit in the interval, waiting locks, longest query, replication lag, rows/s read
  and written, WAL/s, new temp files and deadlocks. One small query every 2, 5, 10 or
  30 seconds on its own read-only connection, so it keeps beating while the main window
  is busy; history of 5, 15 or 30 minutes in memory only; Pause. Tiles turn orange or
  red at the health report thresholds (the Nibbler looks shocked at red); a click on a
  tile opens the matching query in the main window. Closes on disconnect.
- A click on a pulse tile or an Advisor finding finds its query also when it was moved
  or renamed in the tree (by name), and otherwise runs that query from the built-in
  starter library in the SQL tab (it did nothing when the library differed).
- Built-in branch in the query tree: on top of our own library, a read-only branch in
  italics "Built-in · QNibbler <version>" with the starter library of this version, so
  new and improved queries arrive with every update. A built-in query cannot be edited, moved
  or deleted (Save to library… in the SQL tab keeps a copy among our own). Pulse
  tiles and Advisor buttons look in our library first, then select the built-in query
  in the tree. Hidden when the tree already is the built-in library (no query file).

## 2.4.1 – 2026-11-30

- Fixed (since 2.3.0): a left click on a grid cell did nothing. The cells that catch
  the right-click were built on a label that handles clicks itself, so the click never
  reached the grid: no selected row, no cell value at the bottom, no detail query and
  no session for Cancel query / Terminate session. A left click selects the cell again.

## 2.4.0 – 2026-11-24

- About window: a livelier look with the icon, name and version on top and an 8-bit
  animation of the Nibbler, an orange pixel critter that walks up to a byte, eats
  four of its bits (a nibble) with crumbs flying, hops with a heart and walks off.
  Runs only while the window is open. Data folder, library, checks and settings
  paths stay below it.
- The Nibbler in the status bar replaces the grey progress bar: he chomps while a
  statement runs, hops when a result arrives, looks shocked at an error (not when
  you cancelled it yourself) and jumps when Stop is pressed; idle, he blinks now
  and then. He is only redrawn when his picture changes.
- Visual Explain: Explain asks PostgreSQL for the plan as JSON (estimates, the query is
  not run) and shows it in the Data tab: the steps as an indented table with each
  step's own share of the cost (a bar; the heaviest step in red), the rows, the own
  cost and the conditions; the full conditions of a clicked step below. Findings on
  top in plain language: a Seq Scan that throws most rows away or runs inside a loop,
  row estimates that are far off (only the first step where it goes wrong, not below a
  Limit), sorts and hashes that spill to disk, parallel workers that did not start.
  Query > Explain analyze… runs the query (one reading statement, after a
  confirmation) and shows measured times and rows. Text shows the plan as psql does,
  Copy JSON copies it, Back to result returns to the grid. Auto-refresh stays paused
  while a plan is shown. Without ANALYZE, a Seq Scan only gets advice when it is
  expensive (cost 1,000 or more) and not on a system catalog.
- Explain advisor: every finding in the plan view now says what to do about it.
  "I see: …", then a suggestion to copy (never run by QNibbler: CREATE INDEX on the
  filter or join columns taken from the plan, ANALYZE for a far-off estimate, a
  work_mem for this session sized from what spilled to disk), a word of caution, and
  buttons for read-only follow-ups (indexes of the table, its statistics, the memory
  or parallel settings) whose result opens in a window on top of the plan. The
  findings and the steps share the space with a movable divider.
- Linux: the applications menu showed a generic icon. The package now carries the icon
  in 512/256/128/64/48 pixels (Icon.png is 1024×1024 and was put in the 512 folder);
  install.sh puts every size in its own folder, writes the menu entry with the full
  path of the icon, and refreshes the icon and menu caches.
- Tested on Windows and Linux (2.3.0 packages): installs and works.
- Advisor (toolbar and Report menu): a quick check-up presented by the Nibbler. It runs
  the health report checks that have a status rule (15 built in: sessions, vacuum,
  cache, connections, security, replication) and lists what it sees, worst first:
  "I see: …", the advice, and a button that opens the matching query in the tree
  (checks.json: new "see" field) or runs the check's own SQL. Checks that need more
  privileges are listed as not checked. Stop cancels it.

## 2.3.0 – 2026-11-24

- Auto-refresh: "Refresh every 5 / 10 / 30 / 60 s" in the toolbar runs the last query
  again, keeping sorting, column widths, scroll position, tab and chart choices; the
  chart follows. Read-only queries only; Stop, disconnecting or a lost connection
  switch it off. An Explain pauses it (the plan stays on screen) until the next query
  runs. A session setting: nothing is saved, the query file is not changed.
- Cancel or terminate a session: a result with a pid column (Active queries, Long
  running queries, Idle in transaction, Blocked sessions, own queries) gets "Cancel
  query" and "Terminate session" under the grid for the clicked row. Always asks
  first (pid, user, database, state, query), never touches QNibbler's own session,
  works in read-only mode, recorded in the history; the result refreshes afterwards.
- Saved connections: connections.json in the data folder (shared, no passwords).
  The connect form picks one or saves the typed details with a name, a colour and a
  production flag. The colour shows as a strip under the toolbar and the name in the
  status bar; a production server is always read-only and is named in the window
  title and in the cancel/terminate confirmation. Saving or changing the connection of
  the current session applies at once. Nothing is saved automatically.
- Format SQL: a Format button in the SQL tab and under SQL and Detail SQL in the edit
  dialog. Clauses on their own line, AND/OR indented (not the AND of BETWEEN), SELECT
  columns under each other, subqueries and CASE indented, keywords in capitals.
  Strings, quoted names, $$ bodies, comments, {column} placeholders, names and the
  order are never touched: the result is checked token by token and refused if the
  query itself would change. A formatted tree query still counts as that query
  (chart settings and detail query keep working).
- Export: "Copy all as CSV" under the grid became one Export… button with a menu:
  Copy as CSV, Copy for a spreadsheet (tab-separated), Save as CSV…, Save as JSON…,
  Save as Excel (.xlsx)…. JSON and Excel write numbers and booleans as such (from
  the column type; bigint values over 15 digits stay text in Excel so nothing is
  rounded), NULL as null / an empty cell. The Excel sheet has a bold frozen header
  with a filter. Works for the detail grid as well (its own result). The CSV…
  button in the toolbar is gone; Query > Export result has the same items.
- Edit dialog: the chart columns are dropdowns with the column names of the query's
  current result ("0 · application_name") instead of number fields; a saved column the
  result does not have shows as "(not in the result)", and saving a chart with such a
  column is refused with the list of columns. The dropdowns follow the SQL while you
  type (also for a new query): connected, the server describes the statement without
  running it; otherwise the names are read from the SELECT list. Plain numbers 0–9
  only when the columns cannot be known (e.g. select *, not connected).
  With chart "none" the column dropdowns are empty and disabled; choosing a chart
  fills them: labels from the first column, values from the first numeric column.
- "Go to data" in the top bar (personal setting, off by default). On: a query run
  for the first time always opens on the Data tab, even with a chart; running the
  same query again keeps the tab you are on. Off: as before (a query with a chart
  opens on the Chart tab, others on the Data tab).
- Right-click on a grid cell (master and detail) opens a menu. First item: View
  record… shows the whole row vertically (column names bold, full values wrapped,
  NULL in grey), with Previous/Next through the rows in grid order and Copy record.
  Also: Copy record as CSV (the values only, one line), Show only rows with this
  value, and on a row with a pid Cancel query… / Terminate session… (asks first, as before).
- Filter bar above the grid (master and detail): a text box keeps the rows where any
  column contains the text; the right-click conditions show next to it, each with a
  checkbox to switch it on and off and a bin to remove it. Conditions on the same
  column combine with OR (auth_method = trust or peer), on different columns with
  AND. Only the loaded rows are filtered, the query is not changed.
  The grid, chart, Export and View record follow the filter; the line above the grid
  says "12 of 40 rows (filtered)". Sorting, auto-refresh and running the same query
  again keep the filter; another query clears it.

## 2.2.0 – 2026-11-24

- The query file is reloaded automatically when it is changed outside QNibbler
  (an editor, git, another user): the tree, the open query and its SQL follow.
  SQL you changed yourself in the editor is kept.
- Fixed: after changing a query with Edit (pencil), the SQL tab kept the old SQL.
- Master-detail: a query can have a detail query; clicking a row runs it with
  that row's values (`{column}`, `{column:ident}`, always safely quoted) and shows
  the result in a second grid. Editable in the edit dialog; two examples in the
  starter library (now 33 queries).
- The empty message line above a result grid is hidden, so the grid starts
  right below the tabs.

## 2.1.0 – 2026-11-23

- A small surprise for DBAs who need a break (it never touches the database).

## 2.0.0 – 2026-11-23

First version under the name QNibbler: QNibble rebuilt from the ground up,
used the same way (log in, pick a query, grid and chart, HTML report).

- Renamed QNibble → QNibbler; settings and the query library are copied once
  from the old QNibble folders.
- No password in the code or in any file; `~/.pgpass` / `PGPASSWORD` supported.
- Read-only sessions by default; statements that can change something ask first.
- Queries and the report run in the background; Stop cancels on the server;
  statement timeout and row limit; lost connections offer to reconnect.
- SQL editor (Cmd/Ctrl+Enter, F5, run selection), Explain, history.
- Sortable grid, cell view, CSV export and copy; booleans shown as true/false.
- Native bar, line and donut charts (no chart library), for any result.
- Query tree editing in the window (add, edit, move, delete), saved at once
  with a `.bak` copy and a check for changes by others.
- Built-in starter library of 31 DBA queries.
- Shared data folder per computer for the query library (macOS
  /Users/Shared/QNibbler, Windows C:\ProgramData\QNibbler, Linux /var/lib/qnibbler).
- Health report: 32 checks with status rules, summary, findings with advice,
  charts, dark mode and print layout; checks editable as JSON.
- Packages for macOS, Windows and Linux (`build/package.sh`), Linux
  `install.sh` with the shared folder.
- Removed: query ID in the window, tree filter, command line.
