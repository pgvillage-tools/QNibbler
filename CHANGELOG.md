# Changelog

Every version of QNibbler. The version number is in `build/VERSION` (see
*Versioning* in the README); a new version starts with a line here.

##Pruts
## 2.5.0 – not released yet

- Connect window in two panes: the saved connections as a list on the left (colour,
  name, "(production)" in bold), the connection details on the right. Clicking a saved
  connection fills the form and puts the cursor in Password; Save as… and Delete sit
  under the list. The divider can be moved; Enter in Password connects.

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
