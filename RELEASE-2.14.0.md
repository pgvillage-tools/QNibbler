# Release 2.14.0 – QNibbler and QNReporter

Frozen on 2026-12-21. Builds on 2.13.0 (which stays in `releases/QNibbler/2.13.0/`).

The release of **QNibbler on virtual desktops**: tried on an Omnissa Horizon desktop
without 3D graphics, which turned up four problems, all fixed here. Also a legend for
heatmaps in reports, and an honest sample report.

## Contents of this folder

| File | Contents |
|---|---|
| `QNibbler-2.14.0-src.tar.gz` | Sources of QNibbler and QNReporter: Go files and specs, go.mod/go.sum, icon, logo, README (for developers), CHANGELOG, TODO, build script and `build/mkdocs`, `docs/` (user manual, sample report), built-in query library, built-in reports and report template, test plans |
| `QNibbler-2.14.0-macos-universal.zip` | QNibbler.app (Apple silicon + Intel, macOS 13 or later) with the user manual inside, and FIRST_START.txt |
| `QNibbler-2.14.0-windows-amd64.zip` | QNibbler.exe and `docs/` (user manual, sample report, FIRST_START.txt) |
| `QNibbler-2.14.0-linux-amd64.tar.xz` | binary, icon in five sizes, desktop entry, install.sh, `docs/` |
| `QNReporter-2.14.0-linux-amd64.tar.xz` | QNReporter for Linux x86-64 (static) and its README |
| `QNReporter-2.14.0-linux-arm64.tar.xz` | QNReporter for Linux ARM64 (static) and its README |
| `QNReporter-2.14.0-windows-amd64.zip` | QNReporter.exe and its README |
| `QNReporter-2.14.0-macos-universal.zip` | QNReporter for macOS (Apple silicon + Intel, ad-hoc signed) and its README |
| `SHA256SUMS` | checksums of the files in this folder (`shasum -a 256 -c SHA256SUMS`) |
| `RELEASE-2.14.0.md` | this file |

Not in the source archive: compiled programs, `dist/`, `fyne-cross/` and the macOS `._` files.

Mesa (software OpenGL for Windows without 3D graphics) is **not** in the Windows package;
the manual and the message box say where to get it.

## Building the packages

On the Mac:

```bash
cd /Volumes/ClaudeData/QNibbler && bash build/package.sh
```

`build/VERSION` is 2.14.0. Copy the seven packages from `dist/` into this folder and write
the checksums of everything in it:

```bash
cd /Volumes/ClaudeData/releases/QNibbler/2.14.0 && shasum -a 256 *.tar.gz *.zip *.tar.xz RELEASE-2.14.0.md > SHA256SUMS
```

## Changes since 2.13.0

**Windows without OpenGL (virtual desktops)**

- On a virtual desktop without 3D graphics (only *Microsoft Basic Display Adapter*),
  QNibbler could not make its window, said nothing and kept running invisibly, one
  process per start. Now it checks OpenGL before opening its window (`internal/glcheck`:
  a hidden window, a context, the version) and, below 2.1, shows a Windows message box
  with what it found, why, and the two ways out, and stops.
- Mesa's software OpenGL next to `QNibbler.exe` (`opengl32.dll` and `libgallium_wgl.dll`
  from mesa-dist-win) now works without more: QNibbler chooses Mesa's llvmpipe driver
  itself, because the default driver (d3d12) opens the window and crashes within half a
  second on a desktop without a graphics card. A `GALLIUM_DRIVER` set by the user is kept.
- The manual has a section *Virtual desktops without 3D graphics*: how to check, and the
  two ways out (3D rendering switched on by the administrator; Mesa next to the exe).

**Query library**

- A new library of your own starts empty. With no `queries.json` yet, the first change
  (e.g. *+ Folder*) saved the whole starter library as your own file: 53 copies that
  never get updated, next to the Built-in branch. Now the file holds only what you add,
  and the tree shows the Built-in branch from the first start.
- Tab moves on to the next field in the multi-line text fields (Description, the advice
  of *Report settings…*, the introductions in the Report builder). On Windows it typed a
  tab character there, so tabbing through the edit dialog left `"description": "\t\t"` in
  the file. The SQL boxes keep Tab for indentation. A description of only spaces, tabs
  or empty lines is saved and read as none, also from older files.

**Reports**

- A heatmap in a report has a legend, as in QNibbler's Chart tab: the lowest value, the
  colour strip, the highest value, and an empty box for "no value". A narrow heatmap is
  made wide enough for its legend.
- The chapter list at the top of a report: both columns start at the same height.

**Sample report**

- `docs/sample-report.html`, shipped since 2.13.0, was stale: made by QNibble 2.0.0 on
  2026-11-19, and it loaded the logo from the internet. It is now the built-in Health
  report made by 2.14.0, from a test database (never a real server), with everything
  inside the page. It is made fresh with every version; two specs guard it: the sample
  must be made by the version in `build/VERSION`, and no file in `docs/` may load
  anything from the internet.

Tests: 602 specs in 22 packages (17 new).

## Upgrading from 2.13.0

- Nothing to do: the query file, `reports.json`, `.qnr` files and the settings keep their
  form. A description of only tabs or spaces in an existing file is cleaned up the next
  time the file is saved.
- Windows on a virtual desktop without 3D graphics: put `opengl32.dll` and
  `libgallium_wgl.dll` from Mesa next to `QNibbler.exe` (see the manual). A
  `GALLIUM_DRIVER` user variable set for 2.13.0 is no longer needed and can be removed:
  `[Environment]::SetEnvironmentVariable('GALLIUM_DRIVER',$null,'User')`.
- A library that 2.13.0 or earlier made by copying the starter library keeps its copies;
  delete the copied folders from your own library if you do not want them (the Built-in
  branch has them all).

## Tested

Windows 11 on an Omnissa Horizon virtual desktop without 3D graphics (Horizon Indirect
Display Driver + Microsoft Basic Display Adapter), 2.14.0:
- without Mesa: the message box "it needs OpenGL 2.1, and this computer offers only
  OpenGL 1.1.0 (GDI Generic)" with the two ways out; QNibbler stops;
- with Mesa 26.3.2 (`opengl32.dll`, `libgallium_wgl.dll`) and the user's `GALLIUM_DRIVER`
  removed: the window opens, started by double-click;
- no `queries.json`: only the Built-in branch, "0 queries · no query file yet"; the new
  dialog; a first folder and query give a file with only those (`next_id` 1001,
  `query_id` 1000);
- Tab in Description moves on to the next field; an existing `"description": "\t\t"` is
  gone after editing the query.

macOS: Tab in the multi-line fields (it already moved on there). Linux, PostgreSQL 16:
the heatmap legend in a report (light and dark, a 7×24 heatmap, empty cells) and the
chapter list columns, checked in a browser; the new sample report, with no request to
the internet.

Specs: run on the Mac with the real drivers (`go vet ./...`, `go test ./...`).

**Not tested:** QNibbler 2.14.0 connected to a database on the Horizon desktop (accounts
not confirmed yet), so the speed of charts and long results with Mesa's software drawing
is not known; the message box on Windows with a real graphics card driver (the check only
reads the version there); `install.sh` putting the manual in `share/doc/qnibbler` on a
real Linux desktop. From 2.11.0 still: the standby fixes on a real standby.

## Known points (see TODO.md)

- QNReporter later: *Import* of a `.qnr` file in QNibbler; `--summary` with the outcome
  as JSON for monitoring.
- An idea still being thought over: optional parts of a query, used only when a
  parameter has a value (the notation is still open).
- Later: in the Report builder a tree to pick queries from; colour the treemap by index
  share; a heatmap for the wide form.
- Long term: master-detail further, a schema browser, "Hide rows with this value".
