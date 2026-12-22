# QNibbler user manual

QNibbler is a PostgreSQL database browser for DBAs: a tree of ready-made queries on the
left, the result as a grid and a chart on the right, and a health report of the whole
server as one HTML file. It runs on macOS, Windows and Linux.

## Getting started

### Installing

- **macOS** (13 Ventura or later): unzip and drag `QNibbler.app` to *Applications*. The app is not signed with an
  Apple Developer ID, so the first time macOS refuses to open it: open *System Settings ›
  Privacy & Security* and click *Open Anyway* next to QNibbler.
- **Windows**: unzip the folder anywhere and start `QNibbler.exe`. The first time Windows
  may say "Windows protected your PC": click *More info* and *Run anyway*. Keep the
  folder together: this manual is in its `docs` folder. On a virtual desktop, see below.
- **Linux**: unpack and run `sudo ./install.sh` to install for everyone (with a shared
  query library for your group), or `./install.sh` to install for yourself only.

### Virtual desktops without 3D graphics

QNibbler draws its window with OpenGL 2.1. A virtual desktop (Citrix, Omnissa Horizon,
Remote Desktop) often has no 3D graphics, and then Windows offers only its own OpenGL
1.1. QNibbler then says so in a message and stops.

- **To check**: *Device Manager › Display adapters*. Only *Microsoft Basic Display
  Adapter* (often next to the virtual desktop's own display driver) means no 3D graphics.
- **Way out 1**: ask the administrator to switch on 3D rendering for the virtual desktop.
  QNibbler then runs as it is.
- **Way out 2**, without the administrator: Mesa's software OpenGL. Download the
  *release-msvc* file of **mesa-dist-win** (github.com/pal1000/mesa-dist-win), and copy
  `opengl32.dll` and `libgallium_wgl.dll` from its `x64` folder next to `QNibbler.exe`.
  QNibbler then draws on the processor: a little slower, fine for its work. Only
  QNibbler uses these files; to undo it, delete them.

QNibbler chooses Mesa's *llvmpipe* driver by itself; the default driver crashes on a
desktop without a graphics card. If you set `GALLIUM_DRIVER` yourself, your choice is
kept.

### Connecting

At start-up the connection form asks for host, port, database, user, password and SSL
mode. *Not now* keeps the window open, so you can browse the queries without a database.

- **Leave the password empty** to use the PostgreSQL password file (`~/.pgpass`, on
  Windows `%APPDATA%\postgresql\pgpass.conf`) or `PGPASSWORD`, as psql does. QNibbler
  never stores a password.
- **Saved**: pick a saved server, or *Save as…* with a name, a colour and a *production*
  flag. Saved servers are shared by every user of the computer, without passwords.
- The last connection (without password) is filled in next time.

### Safe by default

- Sessions are **read-only**: the *Read-only* box at the top right. Anything that can
  change data, settings or sessions asks for confirmation first, also when you switch
  read-only off. A server saved as *production* is always read-only.
- Every statement has a **timeout** (120 seconds) and the grid keeps at most **5,000
  rows** (the rest is counted). Both are in *File › Settings…*.
- **Stop** cancels a running statement on the server; the connection stays usable.

## The window

- **The tree** (left): *Built-in* (in italics) holds the queries that come with QNibbler;
  your own queries are below it.
- **The tabs** (right): *SQL* (the query, which you can edit), *Data* (the result),
  *Chart* and *History* (everything you ran; click to load it again).
- **The toolbar**: Connect, Run, Explain, Stop, Refresh, Pulse, Locks, Storage, Advisor
  and Health report.
- **The status bar**: rows and time, the connection, and the traffic light of a query
  that has a status rule.

## Running queries

- Click a query in the tree. With **Run on click** ticked, a read-only query runs at once;
  otherwise press **Run**.
- **Go to data** ticked: a query always opens on the Data tab. Not ticked: a query with a
  chart opens on the Chart tab. Running the same query again keeps the tab you are on.
- In the SQL tab you can change the query or type your own. With text selected, only
  the selection runs. A script with several statements shows the last result with rows.
- **Refresh** runs the last query again every 5, 10, 30 or 60 seconds (read-only queries
  only); Stop switches it off.
- **Explain** shows the plan as steps with their share of the cost, the heaviest in red,
  and findings in plain words. *Query › Explain analyze…* runs the query and measures
  it. *Text* shows the plan as psql does.

### Values asked when a query runs

A query can ask for values. Write `{name}` where a value goes; a part in **double
brackets** is optional and only used when its value is given:

```sql
select usename, datname, state, query
from pg_stat_activity
where backend_type = 'client backend'
[[and usename = {username}]]
[[and datname = {database}]]
```

Run (or a click with *Run on click*) opens a small box with a field per name. A filled
field puts its value in, always quoted, so a value can never change the query; an empty
field leaves its whole `[[ … ]]` part out, so the query shows everything. A `{name}`
outside double brackets must be filled in. Enter runs, Esc cancels. The box remembers
the last values of each query until you close QNibbler; *Refresh* repeats the query with
the same values without asking, and History shows the SQL as it ran. `{name:ident}` puts
in a name instead of a value (`order by {column:ident}`).

Double brackets in strings, comments, and PostgreSQL's own brackets (`tags[1]`,
`ARRAY[[1,2],[3,4]]`) are left alone. *Format* puts each optional part on a line of its
own. Queries that ask for values cannot run in a report or in the Advisor. The demo
*QNibbler demo › Sessions, filter by user or database* shows how it works.

## Results

- Click a **column header** to sort; click again to reverse.
- Click a **cell** to see its full value at the bottom; the copy button copies it.
- **Filter rows…** (above the grid) keeps the rows that contain the text. It only filters
  what is loaded; the query does not change. *Clear filter* removes it.
- **Right-click a cell**: View record, Copy record as CSV, Show only rows with this
  value.
- **A pid column** (e.g. *Active queries*): right-click a row for *Explain query*,
  *Cancel query* or *Terminate session*. Cancel and Terminate always ask first.
- **Export…** (under the grid): copy as CSV or for a spreadsheet, or save as CSV, JSON
  or Excel.
- **Detail query**: some queries have one. Click a row and the detail for that row
  appears in a second grid below.

## Charts

- Any result can be charted: pick **bar, line, donut or heatmap** and the columns in the
  Chart tab. A query with a chart opens it after running.
- A **heatmap** takes three columns: the rows, the columns and the value (e.g. day, hour
  and count). Point at a cell for its value; an empty cell has no value in the result.
- **Colour** (bar, line, heatmap): pick a colour from the palette. *Save to library*
  stores it with the query.
- A column whose name says percent (`pct`, `percent`, `%`) gets an axis up to 100.

## The query library

### Built-in and your own

The *Built-in* queries are read-only and come new with every version. To change one,
open it and use **Save to library…** in the SQL tab: the copy goes among your own queries.

Your own library starts empty. Your first query or folder creates its file in the data
folder, holding only what you add.

### Changing the tree

Under the tree: **+ Query**, **+ Folder**, **Edit** (pencil), **Delete** (bin) and
**▲ ▼**. A new item goes into the selected folder, or right after the selected query.
*Edit* changes every field, including the folder (to move a query elsewhere) and the
chart.

- **Save to library…** (SQL tab) stores the SQL of the editor with the chart you chose,
  as a new query or into the query it came from.
- **Format** (SQL tab and edit dialog) lays out the SQL: new lines, indents, keywords in
  capitals. Nothing else changes; it refuses if the query itself would change.
- Every change is saved at once. The first change of a session keeps a `.bak` copy of the
  file; if someone else changed the library meanwhile, QNibbler asks first.

### Report settings of a query

In the edit dialog, **Report settings…** sets how a query is judged, in the status bar,
in reports and by the Advisor:

- **Status**: warn or critical when a value is above, below or equal to something, or
  when there are rows. Without a rule a query is *Info*.
- **Advice**: what to do about it, shown with the finding.
- **From version**: the lowest PostgreSQL version the query works on; older servers skip it.
- **Look further**: a broader query to look at next.

### Detail queries

In the edit dialog, *Detail name* and *Detail SQL* make a detail query. Write
`{column}` for the value of that column in the clicked row, or `{column:ident}` for it
as a name (`from {schemaname:ident}.{tablename:ident}`). Values are always quoted, so a
value can never change the query. The built-in *Roles and their tables* and *Tables and
their indexes* are examples.

## Tools

- **Pulse**: a separate window with nine live tiles (connections, transactions, cache
  hit, locks, longest query, replication, rows, WAL, temp files) over 5 to 30 minutes.
  Click a tile to look deeper.
- **Locks**: who blocks whom, as a tree. The sessions that cause it are on top in red.
  Right-click a session for Explain, Cancel or Terminate; *As a table* opens *Blocked
  sessions* in the main window.
- **Storage**: the tables as blocks sized by disk space, per schema. *Colour by* colours
  them by **dead rows** (orange from 10 %, red from 20 %) or by **index share**, the part
  of a table's size taken by its indexes (orange from 50 %, red from 75 %, tables under
  8 MB stay green; these limits are in *File › Settings…*). The legend shows the limits,
  and the schema selector counts the orange and red tables of the colouring. Click a
  schema to zoom in, click a table for its vacuum history and index share, right-click
  it for its indexes.
- **Advisor**: a quick check-up. It runs every query with a status rule (yours and the
  built-in ones) and lists what it sees, with advice and a button that opens the query.

## Reports

### Making a report

**Health report…** picks a report, runs it, writes it as one HTML file and opens it in
your browser. The file needs nothing else: you can mail it, and it opens offline.

- Two reports are built in: **Health report** (the full check-up) and **Quick check**
  (what hurts soonest).
- Every query in the report gets a status: OK, warning, critical, error or skipped. The
  top of the report has a summary and the findings, with advice.
- A query you may not run (e.g. `pg_hba.conf rules` without superuser) is marked as
  failed or skipped; the rest of the report is not affected.

### The Report builder

**Report › Report builder…** makes your own reports. *Duplicate* a built-in report or
start with *New*, add chapters, and *Add queries…*. That shows the queries as a tree,
as the main window does: click a folder's name to open it, tick the box of a query, or
of a folder for all its queries (subfolders too; a folder says "(3 of 5)" when partly
ticked). The search shows the queries with every word in their name, folder or
description and opens their folders; your ticks stay. *Select none* starts over. The
queries are added in the order of the tree. Select a query in the report for:

- **Show**: table, chart or both;
- **Rows**: the most rows shown (the status still looks at every row);
- **Title**: instead of the query's name;
- **Status**: the query's own rule, or a rule for this report only.

Your reports are shared by every user of the computer, like the query library.

### Reports on a server: QNReporter

**Export…** in the Report builder writes the report as one `.qnr` file, with a copy of
every query it uses. On a server, **QNReporter** runs that file against a database and
writes the same HTML report, for example every week from cron. QNReporter has its own
packages and its own README.

A `.qnr` file is a snapshot: after changing a query, export the report again.

**Import…** takes a `.qnr` file in, for instance from a colleague. The report is added
to your reports, and its queries are copied into a new folder of your query library
named after it, *Imported · <title>*, with new numbers: nothing of yours is doubled or
overwritten. Keep the folder, move the queries into your own folders (pencil › Folder;
the report keeps working), or delete them and add your own versions to the report.

With `--summary FILE`, QNReporter also writes the result as JSON for a monitoring
system: the counts, every finding and the exit code (see its README).

## Data folder and settings

The query library (`queries.json`) and the reports (`reports.json`) belong to the
computer: every user works with the same ones. They never contain passwords.

| System | Data folder |
|---|---|
| macOS | `/Users/Shared/QNibbler` |
| Windows | `C:\ProgramData\QNibbler` |
| Linux | `/var/lib/qnibbler` (made by `sudo ./install.sh`), otherwise `~/QNibbler` |

- **Windows**: give the users *Modify* rights on that folder; by default a file made by one
  user can only be read by the others.
- **Linux**: every member of the installing user's group can change the library; add
  users with `usermod -aG <group> <user>`.
- *File › Open data folder* opens it; *Help › About QNibbler* shows the folder and files
  in use.

Your own settings are in *File › Settings…*: the query file, the report file name, the
row limit, the statement timeout, and for Storage the colouring it opens with and the
limits of the index share. *Run on click* and *Read-only* are remembered from
the tick boxes at the top right.

## Keyboard and tips

- **⌘+Enter** (Mac) or **Ctrl+Enter**, or **F5**: run the SQL. With text selected, only the
  selection runs.
- **Click a header**: sort; again: reverse. **Click a cell**: its full value at the bottom.
- **Right-click a cell**: View record, Copy record as CSV, Show only rows with this value;
  on a row with a pid also Explain, Cancel and Terminate.
- **Run on click** off: browse the tree without running anything.
- **Read-only** stays on unless you need to change something; a production server is
  always read-only.
- **Leave the password empty** to use `~/.pgpass` or `PGPASSWORD`.
- **Save to library…** keeps a changed built-in query as your own.
- **Report settings…** in the edit dialog gives a query a traffic light, used by the
  status bar, the Advisor and every report.
- **Show only findings** at the top of a report hides everything that is fine.
- **A report opened in the browser** prints well: the layout adapts for paper.

---
Nibble-IT · www.nibble-it.nl
