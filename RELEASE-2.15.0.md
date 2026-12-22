# Release 2.15.0 – QNibbler and QNReporter

Frozen on 2026-12-22. Builds on 2.14.0 (which stays in `releases/QNibbler/2.14.0/`).

Four items of the to-do list: heatmaps in the wide form, the Storage treemap coloured by
index share, *Import…* of a `.qnr` file with a JSON summary from QNReporter, and a tree
to pick queries from in the Report builder.

## Contents of this folder

| File | Contents |
|---|---|
| `QNibbler-2.15.0-src.tar.gz` | Sources of QNibbler and QNReporter: Go files and specs, go.mod/go.sum, icon, logo, README (for developers), CHANGELOG, TODO, build script and `build/mkdocs`, `docs/` (user manual, sample report), built-in query library, built-in reports and report template, test plans |
| `QNibbler-2.15.0-macos-universal.zip` | QNibbler.app (Apple silicon + Intel, macOS 13 or later) with the user manual inside, and FIRST_START.txt |
| `QNibbler-2.15.0-windows-amd64.zip` | QNibbler.exe and `docs/` (user manual, sample report, FIRST_START.txt) |
| `QNibbler-2.15.0-linux-amd64.tar.xz` | binary, icon in five sizes, desktop entry, install.sh, `docs/` |
| `QNReporter-2.15.0-linux-amd64.tar.xz` | QNReporter for Linux x86-64 (static) and its README |
| `QNReporter-2.15.0-linux-arm64.tar.xz` | QNReporter for Linux ARM64 (static) and its README |
| `QNReporter-2.15.0-windows-amd64.zip` | QNReporter.exe and its README |
| `QNReporter-2.15.0-macos-universal.zip` | QNReporter for macOS (Apple silicon + Intel, ad-hoc signed) and its README |
| `SHA256SUMS` | checksums of the files in this folder (`shasum -a 256 -c SHA256SUMS`) |
| `RELEASE-2.15.0.md` | this file |

Not in the source archive: compiled programs, `dist/`, `fyne-cross/` and the macOS `._` files.

## Building the packages

On the Mac:

```bash
cd /Volumes/ClaudeData/QNibbler && bash build/package.sh
```

`build/VERSION` is 2.15.0. Copy the eight packages from `dist/` into this folder and write
the checksums of everything in it:

```bash
cd /Volumes/ClaudeData/releases/QNibbler/2.15.0 && shasum -a 256 *.tar.gz *.zip *.tar.xz RELEASE-2.15.0.md > SHA256SUMS
```

## Changes since 2.14.0

**Charts**

- A heatmap in the **wide form**: a result that already is the grid, one column per value
  across (as `crosstab()` or `count(*) filter (where …) as …` give it), is shown as a
  heatmap without rewriting the query. In the Chart tab and the edit dialog a heatmap has
  *Long* (rows, columns, value) or *Wide*: only the column for the rows is picked, every
  number column becomes a heatmap column in the order of the SQL, text columns are left
  out. Legend, pointing at a cell and empty cells as for the long form, also in reports
  and `.qnr` files. In the query file `"heat_layout": "wide"`.
- QNibbler demo: a new query *Sessions per database and state* (a wide heatmap), and
  *Random week, one column per day* is now a wide heatmap, next to *Random week as a
  heatmap* in the long form.

**Storage**

- *Colour by* in the Storage window: dead rows (as before) or **index share**, the part
  of a table's size taken by its indexes. Orange from 50 %, red from 75 %, tables under
  8 MB stay green. The legend shows the limits; the schema selector, the summary line,
  the line under the mouse and the table panel follow the colouring.
- *File › Settings…* has a Storage part: the colouring the window opens with and the
  limits of the index share, checked on saving. The dead-row limits stay fixed.

**Reports and QNReporter**

- **QNReporter `--summary FILE`** (`-` for the standard output): the result as JSON for a
  monitoring system: report, host, database, time, overall status, exit code, counts, the
  findings worst first and the path of the HTML. Also written when there is no report
  (exit 3), with the error. With `-` the line on the screen goes to the standard error.
- **Import…** in the Report builder, a convenience next to Export: a `.qnr` file becomes
  a report here (" (2)" when the title exists), its queries copied with new numbers into
  a folder named after the report, *Imported · <title>*. Nothing of yours is doubled or
  overwritten; keep, move or delete the copies. A summary says what came in.

**Report builder**

- **Add queries… as a tree**, as in the main window: Built-in, then your own folders,
  closed. Clicking a name opens a folder; only the box ticks. A folder's box ticks all its
  queries, subfolders too, except the greyed ones that need a master row; a partly ticked
  folder says "(3 of 5)". The search shows the matching queries and opens their folders;
  ticks stay. *Select none*. Added in the order of the tree; the status line says what
  was added and what skipped.

**Sample report**

- `docs/sample-report.html` made by 2.15.0 (built-in Health report, test database).

Tests: 650 specs in 22 packages (48 new).

## Upgrading from 2.14.0

- Nothing to do: the query file, `reports.json`, `.qnr` files and the settings keep their
  form; the new fields (`heat_layout` in the query file and in `.qnr` files, the Storage
  settings in `config.json`) are only written when used.
- Do not go back to 2.14.0 with a query file that has wide heatmaps: 2.14.0 does not know
  `heat_layout` and drops it when it saves the file.

## Tested

macOS, QNibbler 2.15.0 (dev build) against PostgreSQL 18.7 (`10.0.200.110`, read-only):
- the wide heatmap in the Chart tab (*Sessions per database and state*, *Random week, one
  column per day*), *Save to library…* into Personal and reopened as Wide, in an HTML
  report with its legend, and the built-in demo opening as Wide by itself;
- Storage: *Colour by* both ways; index share with the default 8 MB (nearly all green on
  this small database) and with 0 MB set in Settings while the window was open (orange
  and red at once, legend, summary line, schema selector, line under the mouse, the table
  panel for an orange and a red table); opening the window by index share from Settings;
- *Export…* and *Import…* of a report twice: reports *Tester 1 (2)* and *(3)* with folders
  *Imported · Tester 1 (2)* and *(3)*, the summary dialog, the imported report run (the
  wide heatmap came through);
- QNReporter from the sources: `--summary` to a file, `--summary -` with only JSON on the
  standard output, and a run that could not connect (exit 3, `error`, `"findings": []`);
- *Add queries…* as a tree: folders open by their name, six queries from two folders
  added in one go, in tree order.

Specs: run on the Mac with the real drivers (`go vet ./...`, `go test ./...`).

**Not tested:** the refusal of impossible index share limits in Settings (warning 80,
critical 70; only by the specs); in the tree of *Add queries…*: ticking a whole folder
with its "(3 of 5)" count, the search keeping the ticks, *Select none*, and the status
line for skipped queries (only by the specs); the packages on Windows and Linux;
QNReporter's `--summary` from a package on a Linux server. From 2.11.0 still: the standby
fixes on a real standby.

## Known points (see TODO.md)

- Next: optional parts of a query in double brackets, `[[where usename = {username}]]`,
  used only when the value is given (TODO 5), built so that it can be removed without a
  trace.
- Long term: master-detail further, a schema browser, "Hide rows with this value".
