# Release 2.13.0 – QNibbler and QNReporter

Frozen on 2026-12-16. Builds on 2.12.0 (which stays in `releases/QNibbler/2.12.0/`).

The release of the **user manual**: it ships inside every package and opens from the
Help menu.

## Contents of this folder

| File | Contents |
|---|---|
| `QNibbler-2.13.0-src.tar.gz` | Sources of QNibbler and QNReporter: Go files and specs, go.mod/go.sum, icon, logo, README (for developers), CHANGELOG, TODO, build script and `build/mkdocs`, `docs/` (user manual, sample report), built-in query library, built-in reports and report template, test plans |
| `QNibbler-2.13.0-macos-universal.zip` | QNibbler.app (Apple silicon + Intel, macOS 13 or later) with the user manual inside, and FIRST_START.txt |
| `QNibbler-2.13.0-windows-amd64.zip` | QNibbler.exe and `docs/` (user manual, sample report, FIRST_START.txt) |
| `QNibbler-2.13.0-linux-amd64.tar.xz` | binary, icon in five sizes, desktop entry, install.sh, `docs/` |
| `QNReporter-2.13.0-linux-amd64.tar.xz` | QNReporter for Linux x86-64 (static) and its README |
| `QNReporter-2.13.0-linux-arm64.tar.xz` | QNReporter for Linux ARM64 (static) and its README |
| `QNReporter-2.13.0-windows-amd64.zip` | QNReporter.exe and its README |
| `QNReporter-2.13.0-macos-universal.zip` | QNReporter for macOS (Apple silicon + Intel, ad-hoc signed) and its README |
| `SHA256SUMS` | checksums of the files in this folder (`shasum -a 256 -c SHA256SUMS`) |
| `RELEASE-2.13.0.md` | this file |

Not in the source archive: compiled programs, `dist/`, `fyne-cross/` and the macOS `._` files.

## Building the packages

On the Mac:

```bash
cd /Volumes/ClaudeData/QNibbler && bash build/package.sh
```

`build/VERSION` is 2.13.0. Every QNibbler package gets the documentation folder made by
`build/mkdocs` from `docs/`. Copy the seven packages from `dist/` into this folder and
write the checksums of everything in it:

```bash
cd /Volumes/ClaudeData/releases/QNibbler/2.13.0 && shasum -a 256 *.tar.gz *.zip *.tar.xz RELEASE-2.13.0.md > SHA256SUMS
```

## Changes since 2.12.0

**User manual**

- A new user manual, `docs/MANUAL.md`: short, for users only (getting started, the
  window, running queries, results, charts, the query library, tools, reports, data
  folder and settings, keyboard and tips).
- It ships with every package as a readable page, with the logo and a list of chapters,
  offline, in light and dark mode: on macOS inside `QNibbler.app` (so it moves along to
  Applications), on Windows next to `QNibbler.exe`, on Linux `install.sh` puts it in
  `share/doc/qnibbler`.
- **Help › User manual** opens it in the browser; **Help › Keyboard and tips** opens it at
  that chapter. The old tips window is gone: its text was centred, broke lines in the
  middle of sentences and ran off the screen under its OK button.
- Everything in `docs/` ships from now on, every `.md` also as a page (`build/mkdocs`, with
  a small Markdown converter of its own, `internal/mdhtml`, standard library only): the
  sample report is in the packages too. `FIRST_START.txt` points to the manual; on macOS
  it is next to the app.
- The README is for developers now (building, tests, file formats, the data folder,
  project layout) and no longer in the packages.

**Built-in library**

- The descriptions no longer name QNibbler where QNReporter runs the same query too:
  *Settings changed from default* and *Locks per mode* speak of "the session running the
  query".
- *pg_hba.conf rules* has a real description (it only said "Needs superuser").

**QNReporter**

- Its README says that a `.qnr` file is a snapshot: after changing a query in QNibbler,
  export the report again and copy the new file to the server.

**Packages**

- The macOS app needs macOS 13 (Ventura) or later, and says so. The Go version it is
  built with needs it, but the app claimed to run from macOS 11, where it would have
  started and failed instead of being refused by macOS.

**Tests**

- The QNReporter spec for a failed connection expected "cannot connect to db1"; with the
  real driver the message is "robert@db1:5432/sales". The spec now accepts both
  (QNReporter itself was right; the spec was wrong since 2.12.0).
- 585 specs in 21 packages (29 new: Markdown to HTML and the documentation folder;
  finding the manual from the program).

## Upgrading from 2.12.0

- Nothing to do: the query file, `reports.json`, `.qnr` files and the settings keep their
  form.
- macOS: drag the new `QNibbler.app` over the old one in Applications; the manual comes
  along inside it. Needs macOS 13 or later.
- Linux: run `install.sh` again (with sudo as before); it also puts the manual in
  `share/doc/qnibbler`.
- Windows: replace the whole folder, so `docs/` stays next to `QNibbler.exe`.
- A `.qnr` file made with 2.12.0 keeps the old query descriptions until it is exported
  again.

## Tested

macOS, 2.13.0: `go test ./...` on the Mac with the real drivers (all packages pass);
the macOS package built (no more "built for newer macOS version" warnings expected after
raising the minimum); the app installed in Applications: *Help › User manual* opens
`MANUAL.html` from inside the app, with the logo and the list of chapters;
*Help › Keyboard and tips* opens it at that chapter; the dev build says where it looked
when the manual is not there. The manual page checked in a browser in light and dark
mode and at widths 480 to 1000 pixels: code stays on one line, the chapter list columns
line up, the page never gets wider than the window.

Specs: 585 on Linux, 584 pass and 1 is skipped by design (it prints the test plans with
DUMP=1); `go vet` clean for Linux, macOS and Windows.

**Not tested:** the Windows and Linux packages running (their contents are checked:
`docs/` with the manual next to the program); *Help* on Windows and Linux; `install.sh`
putting the manual in `share/doc/qnibbler` on a real Linux desktop (the function was run
in a test folder). From 2.11.0 still: the standby fixes on a real standby.

## Known points (see TODO.md)

- QNReporter later: *Import* of a `.qnr` file in QNibbler; `--summary` with the outcome
  as JSON for monitoring.
- An idea still being thought over: optional parts of a query, used only when a
  parameter has a value (the notation is still open).
- Later: in the Report builder a tree to pick queries from, and a legend for heatmaps in
  the report; colour the treemap by index share; a heatmap for the wide form.
- Long term: master-detail further, a schema browser, "Hide rows with this value".
