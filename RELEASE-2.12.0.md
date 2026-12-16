# Release 2.12.0 – QNibbler and QNReporter

Frozen on 2026-12-15. Builds on 2.11.0 (which stays in `releases/QNibbler/2.11.0/`).

This is the first release with **QNReporter**, the report generator for servers without a
desktop. It has its own packages in this folder and comes from the same sources.

## Contents of this folder

| File | Contents |
|---|---|
| `QNibbler-2.12.0-src.tar.gz` | Sources of QNibbler and QNReporter: Go files and specs, go.mod/go.sum, icon, logo, README, CHANGELOG, TODO, build script, built-in query library, built-in reports and report template, test plans, sample report |
| `QNibbler-2.12.0-macos-universal.zip` | QNibbler.app (Apple silicon + Intel) |
| `QNibbler-2.12.0-windows-amd64.zip` | QNibbler.exe |
| `QNibbler-2.12.0-linux-amd64.tar.xz` | binary, icon in five sizes, desktop entry, install.sh |
| `QNReporter-2.12.0-linux-amd64.tar.xz` | QNReporter for Linux x86-64 (static, no libraries needed) and its README |
| `QNReporter-2.12.0-linux-arm64.tar.xz` | QNReporter for Linux ARM64 (static) and its README |
| `QNReporter-2.12.0-windows-amd64.zip` | QNReporter.exe and its README |
| `QNReporter-2.12.0-macos-universal.zip` | QNReporter for macOS (Apple silicon + Intel, ad-hoc signed) and its README |
| `SHA256SUMS` | checksums of the files in this folder (`shasum -a 256 -c SHA256SUMS`) |
| `RELEASE-2.12.0.md` | this file |

Not in the source archive: compiled programs, `dist/`, `fyne-cross/` and the macOS `._` files.

## Building the packages

On the Mac:

```bash
cd /Volumes/ClaudeData/QNibbler && bash build/package.sh
```

`build/VERSION` is 2.12.0. The default targets are `mac windows linux reporter`; the
target `reporter` alone builds only the four QNReporter packages (pure Go, so no
fyne-cross is needed; `lipo` for the macOS one). Copy the seven packages from `dist/`
into this folder and write the checksums of everything in it:

```bash
cd /Volumes/ClaudeData/releases/QNibbler/2.12.0 && shasum -a 256 *.tar.gz *.zip *.tar.xz RELEASE-2.12.0.md > SHA256SUMS
```

## Changes since 2.11.0

**Reports**

- The Nibble logo is built into the program and written into every report as a data
  URI, instead of being fetched from nibble-it.nl each time a report is opened. A report
  works offline and on closed networks, makes no request to the internet, and looks the
  same in years to come. The logo cannot be changed; it still links to nibble-it.nl.
- **Export…** in the Report builder, for every report including the built-in ones: one
  `.qnr` file with the report and a copy of every query it uses (and their look further
  queries), numbered 1, 2, 3 … inside the file. Library numbers differ per computer, so
  `reports.json` cannot be taken elsewhere; a `.qnr` can. Queries with `{name}`
  parameters, or no longer in the library, are left out and listed.
- A report says which program made it: QNibbler or QNReporter.

**QNReporter**

- Runs a `.qnr` file or a built-in report against one database and writes the same HTML
  report. One database per run: one cron line per database, or a script of your own.
- Connection as psql: `--host --port --db --user --sslmode`, or the `PG*` variables and
  `PGSERVICE`. The password only from `~/.pgpass` or `PGPASSWORD`; it is never written
  into the report. No connection file.
- Always read-only, with a statement timeout (`--timeout`, default 120 s) and
  application_name QNReporter.
- `--out` with `{host} {db} {date} {time} {report}`; default
  `{report}-{host}-{db}-{date}.html`.
- One line on the screen; exit code 0 OK, 1 warnings or failed checks, 2 critical, 3 no
  report (bad options, no connection, unreadable file).
- `--list` shows what a file or built-in report holds; `--version`, `--help`.
- Pure Go, one file of about 10 MB. The README in the package has examples for cron and
  a systemd timer, and the install steps for Linux, macOS and Windows.

**Packages**

- The README, the icon and the other documents in a package are readable by every user
  (`rw-r--r--`). Up to 2.11.0 they took the permissions of the USB stick they were built
  from (`rwx------`), so after a root install into `/opt` other users could not read
  them.

Tests: 556 specs in 20 packages (23 new: the logo inside the report; the `.qnr` file;
QNReporter).

## Upgrading from 2.11.0

- Nothing to do for QNibbler: the query file, `reports.json` and the settings keep their
  form.
- QNReporter is new: unpack it on the server, see `docs/README.md`. The role it connects
  as needs `pg_monitor` (or superuser) for the full report; a check it may not run is
  shown as failed.
- A `.qnr` file is a frozen copy: a later change to a query in QNibbler reaches the
  server only when you export the report again.

## Tested

macOS, PostgreSQL 18.7 (2.12.0): reports with the logo inline, also with the network
off. *Export…* of an own report (Robert.qnr): the query renumbered to 1, its own rule,
the path in the library kept. QNReporter (built on the Mac): `--report "Quick check"`
gave 1 warning and exit 1, the file name with host, database and date, the report with
QNReporter, the inline logo and no password, the session seen as application_name
QNReporter; `--file Robert.qnr` gave 1 critical and exit 2, with the own rule, the
multi-line advice and the chart; `--list` ("1 chapter, 1 query"). The four QNReporter
packages checked: right binary per platform (static Linux amd64 and arm64, universal
macOS, Windows console), version 2.12.0, README readable by all.

Linux database server (Red Hat, PostgreSQL 18.7): QNReporter from the Linux amd64
package, run on the server itself against database `duo` over the network, with
`--file ph.qnr` (an own export) and `--out ~/report-{db}-{date}.html`: 0 critical,
4 warnings, 0 failed, 11 passed, report in 333 ms. The session was read-only with the
2-minute statement timeout, application_name QNReporter, no password in the report.

On Linux with PostgreSQL 16: QNReporter running the Health report, 0 failed checks,
exit 2; export and re-reading of every built-in report gives the same report.

Specs: 556 on Linux, 555 pass and 1 is skipped by design (it prints the test plans with
DUMP=1); `go vet` clean for Linux, macOS and Windows.

**Not tested:** QNReporter on Linux arm64 and on Windows (the packages were checked, not
run there); from 2.11.0 still: the standby fixes on a real standby. QNibbler on
Windows and Linux, as with earlier versions.

## Known points (see TODO.md)

- QNReporter later: *Import* of a `.qnr` file in QNibbler; `--summary` with the outcome
  as JSON for monitoring.
- An idea still being thought over: optional parts of a query, used only when a
  parameter has a value (the notation is still open).
- Later: in the Report builder a tree to pick queries from, and a legend for heatmaps in
  the report; colour the treemap by index share; a heatmap for the wide form.
- Long term: master-detail further, a schema browser, "Hide rows with this value".
