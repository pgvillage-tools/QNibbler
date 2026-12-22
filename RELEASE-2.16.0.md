# Release 2.16.0 – QNibbler and QNReporter

Frozen on 2026-12-22. Builds on 2.15.0 (which stays in `releases/QNibbler/2.15.0/`).

One item of the to-do list: **values asked when a query runs**, with optional parts in
double brackets. Built so that it can be taken out without a trace.

## Contents of this folder

| File | Contents |
|---|---|
| `QNibbler-2.16.0-src.tar.gz` | Sources of QNibbler and QNReporter: Go files and specs, go.mod/go.sum, icon, logo, README (for developers), CHANGELOG, TODO, build script and `build/mkdocs`, `docs/` (user manual, sample report), built-in query library, built-in reports and report template, test plans |
| `QNibbler-2.16.0-macos-universal.zip` | QNibbler.app (Apple silicon + Intel, macOS 13 or later) with the user manual inside, and FIRST_START.txt |
| `QNibbler-2.16.0-windows-amd64.zip` | QNibbler.exe and `docs/` (user manual, sample report, FIRST_START.txt) |
| `QNibbler-2.16.0-linux-amd64.tar.xz` | binary, icon in five sizes, desktop entry, install.sh, `docs/` |
| `QNReporter-2.16.0-linux-amd64.tar.xz` | QNReporter for Linux x86-64 (static) and its README |
| `QNReporter-2.16.0-linux-arm64.tar.xz` | QNReporter for Linux ARM64 (static) and its README |
| `QNReporter-2.16.0-windows-amd64.zip` | QNReporter.exe and its README |
| `QNReporter-2.16.0-macos-universal.zip` | QNReporter for macOS (Apple silicon + Intel, ad-hoc signed) and its README |
| `SHA256SUMS` | checksums of the files in this folder (`shasum -a 256 -c SHA256SUMS`) |
| `RELEASE-2.16.0.md` | this file |

Not in the source archive: compiled programs, `dist/`, `fyne-cross/` and the macOS `._` files.

## Building the packages

On the Mac:

```bash
cd /Volumes/ClaudeData/QNibbler && bash build/package.sh
```

`build/VERSION` is 2.16.0. Copy the eight packages from `dist/` into this folder and write
the checksums of everything in it:

```bash
cd /Volumes/ClaudeData/releases/QNibbler/2.16.0 && shasum -a 256 *.tar.gz *.zip *.tar.xz RELEASE-2.16.0.md > SHA256SUMS
```

## Changes since 2.15.0

**Queries**

- **Values asked when a query runs.** A `{name}` in a query's own SQL is asked for in a
  small box when the query runs (Run, or a click with *Run on click*). A part in double
  brackets is optional: used when its value is given, left out whole when it is empty.

  ```sql
  select usename, datname, state, query
  from pg_stat_activity
  where backend_type = 'client backend'
  [[and usename = {username}]]
  [[and datname = {database}]]
  ```

  Values are quoted as in detail queries (`{name:ident}` for a name), so a value cannot
  change the query. A `{name}` outside double brackets is required: *Run* stays disabled
  until it has a value. Enter runs, Esc cancels. The last values are kept per query for
  the session (nothing on disk); Refresh repeats the SQL as it ran; History shows it.
  Double brackets in strings, quoted names, comments and dollar-quoted bodies, and
  PostgreSQL's own brackets (`tags[1]`, `ARRAY[[1,2],[3,4]]`), are left alone. *Format*
  puts each optional part on a line of its own.
- Built to be taken out without a trace: nothing new in the query file, no setting; all
  of it in `internal/optsql` (with its specs) and `ui_optsql.go`, called at two points
  (`askParams` in `runSQL`, `optsql.Layout` in `formatSQL`). The README says what to
  delete.
- New built-in demo query *QNibbler demo › Sessions, filter by user or database*.
- Queries with `{name}` are described as "asks for values" instead of "needs a master
  row" (Add queries…, the Report builder, the report). Reports, the Advisor and
  QNReporter still skip them.

**Sample report**

- `docs/sample-report.html` made by 2.16.0 (built-in Health report, test database).

Tests: 667 specs in 23 packages (17 new, in `internal/optsql`).

## Upgrading from 2.15.0

- Nothing to do: the query file, `reports.json`, `.qnr` files and the settings keep their
  form.
- A query of your own that used `{name}` in its own SQL (not as a detail query) failed on
  the server before; it now asks for the value.
- Going back to 2.15.0 is safe, but there a query with `[[ … ]]` or `{name}` fails on the
  server again (the SQL is kept as it is).

## Tested

macOS, QNibbler 2.16.0 (dev build) against PostgreSQL 18.7 (`10.0.200.110`, read-only),
with a query of the user's own on `pg_settings`:
- an optional part with a value (1 row, `WHERE TRUE AND name = 'DateStyle'`) and empty
  (the part left out, 400 rows);
- the same name required (`WHERE name = {parameter}`): the hint "required", *Run*
  disabled while empty, a ✓ when filled;
- the last value remembered on the next run; Esc runs nothing; History shows the SQL as
  it ran; Refresh every 5 s repeats it without asking;
- Format in the edit dialog: the part on a line of its own;
- the box as high as its fields.

Linux, PostgreSQL 16: the new demo query with no values, with a user, and with a database
that does not exist (1, 1 and 0 rows); `internal/optsql` and Format followed by its layout
step (the same query, the same result when formatted twice).

Specs: run on the Mac with the real drivers (`go vet ./...`, `go test ./...`).

**Not tested:** the built-in demo query *Sessions, filter by user or database* in the
window (only on PostgreSQL 16 from the code); Explain on a query with values; `{name:ident}`
in the window (only by the specs); the packages on Windows and Linux. From 2.15.0 still:
the refusal of impossible index share limits in Settings, and in the tree of *Add
queries…* ticking a whole folder, the search keeping ticks, *Select none* and the line
about skipped queries (only by the specs). From 2.11.0 still: the standby fixes on a
real standby.

## Known points (see TODO.md)

- Nothing agreed is waiting.
- Long term: master-detail further, a schema browser, "Hide rows with this value".
