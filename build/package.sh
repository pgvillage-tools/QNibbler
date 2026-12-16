#!/bin/bash
# QNibbler (Nibble-IT PostgreSQL Database Browser): build installable packages.
#
#   bash build/package.sh                 # version from build/VERSION, all targets
#   bash build/package.sh 1.2.0           # this version, all targets
#   bash build/package.sh 1.2.0 mac       # only some targets: mac, windows, linux, reporter
#
# Output in dist/:
#   QNibbler-<version>-macos-universal.zip   QNibbler.app (Apple silicon + Intel)
#   QNibbler-<version>-windows-amd64.zip     QNibbler.exe
#   QNibbler-<version>-linux-amd64.tar.xz    binary, icon, desktop entry, install.sh
#   QNReporter-<version>-linux-amd64.tar.xz, -linux-arm64.tar.xz, -windows-amd64.zip,
#   -macos-universal.zip                     the report generator for servers (reporter)
#
# What each target needs (the script checks and says what is missing):
#   mac      a Mac with Go and the Xcode command line tools (xcode-select --install)
#   windows  on a Mac: MinGW-w64 (brew install mingw-w64)
#            or Docker/Podman with fyne-cross; on Windows: Git Bash + MinGW-w64 gcc
#   linux    on Linux: gcc and the X11/OpenGL headers
#            (Debian/Ubuntu: sudo apt install gcc libgl1-mesa-dev xorg-dev)
#            on a Mac: Docker/Podman with fyne-cross
#            (go install github.com/fyne-io/fyne-cross@latest)
#   reporter only Go: QNReporter is pure Go (no window, no C), built for every
#            platform from any machine (the macOS one needs lipo, on a Mac)
#
# Bash 3.2 compatible (the bash that comes with macOS).

set -u
cd "$(dirname "$0")/.." || exit 1
ROOT=$(pwd)

APP=QNibbler
APP_ID=nl.nibble-it.qnibbler
# the oldest macOS the app runs on: the Go toolchain decides (Go 1.27 needs macOS 13);
# raise it when the linker warns "built for newer 'macOS' version (…) than being linked"
MIN_MACOS=13.0

VERSION=""
case "${1:-}" in
	[0-9]*) VERSION=$1; shift ;;
esac
if [ -z "$VERSION" ] && [ -f build/VERSION ]; then
	VERSION=$(tr -d ' \t\r\n' < build/VERSION)
fi
VERSION=${VERSION:-0.0.0}
case "$VERSION" in
	[0-9]*.[0-9]*.[0-9]*) ;;
	*) echo "Version must look like 1.2.3 (got '$VERSION')"; exit 1 ;;
esac
TARGETS=${*:-mac windows linux reporter}
BUILD_NO=$(date +%Y%m%d%H%M)

DIST="$ROOT/dist"
mkdir -p "$DIST"
# build in a temporary folder on the local disk: codesign and the archives
# must not see the "._" files macOS writes on a USB stick (exFAT/FAT)
WORK=$(mktemp -d "${TMPDIR:-/tmp}/qnibbler-package.XXXXXX") || exit 1
trap 'rm -rf "$WORK"' EXIT

HOST=$(uname -s)
LDFLAGS="-s -w -X main.version=$VERSION"
OK=""
SKIPPED=""
FAILED=""

say()  { printf '\n=== %s\n' "$*"; }
have() { command -v "$1" >/dev/null 2>&1; }
ok()   { OK="$OK\n  $1"; }
skip() { SKIPPED="$SKIPPED\n  $1: $2"; echo "Skipped: $2"; }
fail() { FAILED="$FAILED\n  $1: $2"; echo "FAILED: $2"; }

if ! have go; then
	echo "Go is not installed (https://go.dev/dl/)."
	exit 1
fi
echo "QNibbler $VERSION (build $BUILD_NO), $(go version)"

# copy one document (or icon) into a package: readable by everyone, whatever the
# permissions on the source disk (a USB stick gives every file rwx------)
put_doc() { cp "$1" "$2" && chmod 644 "$2"; }

# make_docs DIR: the documentation folder of a package, from docs/. Every file is
# copied, every .md also becomes a readable .html page (the user manual), and
# MANUAL-keyboard-and-tips.html opens the manual at that chapter. Help > User manual
# and Help > Keyboard and tips open these pages. A file added to docs/ ships by itself.
make_docs() {
	go run ./build/mkdocs -logo internal/report/nibble-logo.png -jump keyboard-and-tips docs "$1"
}

# first_start FILE: the short note for the first start, at the top of a package.
first_start() {
	cat > "$1" <<EOF
QNibbler $VERSION - Nibble-IT PostgreSQL Database Browser

Browse a PostgreSQL database with a tree of ready-made queries, see the
results as a sortable grid and as charts, and write a one-click HTML health
report. The connection details are asked when the app starts; the password
is never stored (leave it empty to use ~/.pgpass).
The user manual is in the program: Help > User manual.
The query library (queries.json) is shared by every user of the computer:
macOS /Users/Shared/QNibbler, Windows C:\ProgramData\QNibbler, Linux /var/lib/qnibbler.
EOF
	chmod 644 "$1"
}

# copy_docs DIR: the documentation next to the program (Windows, Linux), in DIR/docs
copy_docs() {
	make_docs "$1/docs" && first_start "$1/docs/FIRST_START.txt"
}

# ---------------------------------------------------------------- macOS
build_mac() {
	say "macOS (Apple silicon + Intel)"
	if [ "$HOST" != "Darwin" ]; then
		skip mac "macOS packages can only be built on a Mac"
		return
	fi
	for t in clang lipo sips iconutil codesign ditto; do
		if ! have $t; then
			skip mac "$t not found; install the Xcode command line tools: xcode-select --install"
			return
		fi
	done
	local out="$WORK/mac"
	mkdir -p "$out"
	for arch in arm64 amd64; do
		echo "Compiling darwin/$arch ..."
		if ! CGO_ENABLED=1 GOOS=darwin GOARCH=$arch \
			MACOSX_DEPLOYMENT_TARGET=$MIN_MACOS \
			CGO_CFLAGS="-mmacosx-version-min=$MIN_MACOS" \
			CGO_LDFLAGS="-mmacosx-version-min=$MIN_MACOS" \
			go build -trimpath -ldflags "$LDFLAGS" -o "$out/$APP-$arch" . ; then
			fail mac "compiling for darwin/$arch failed (see above)"
			return
		fi
	done
	local app="$out/$APP.app"
	mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
	lipo -create -output "$app/Contents/MacOS/$APP" "$out/$APP-arm64" "$out/$APP-amd64" || { fail mac "lipo failed"; return; }

	# icon
	local iset="$out/icon.iconset"
	mkdir -p "$iset"
	for s in 16 32 128 256 512; do
		sips -z $s $s Icon.png --out "$iset/icon_${s}x${s}.png" >/dev/null
		sips -z $((s * 2)) $((s * 2)) Icon.png --out "$iset/icon_${s}x${s}@2x.png" >/dev/null
	done
	iconutil -c icns "$iset" -o "$app/Contents/Resources/icon.icns" || { fail mac "iconutil failed"; return; }

	cat > "$app/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>$APP</string>
	<key>CFBundleDisplayName</key><string>$APP</string>
	<key>CFBundleExecutable</key><string>$APP</string>
	<key>CFBundleIdentifier</key><string>$APP_ID</string>
	<key>CFBundleIconFile</key><string>icon.icns</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>$VERSION</string>
	<key>CFBundleVersion</key><string>$BUILD_NO</string>
	<key>CFBundleInfoDictionaryVersion</key><string>6.0</string>
	<key>LSMinimumSystemVersion</key><string>$MIN_MACOS</string>
	<key>LSApplicationCategoryType</key><string>public.app-category.developer-tools</string>
	<key>NSHighResolutionCapable</key><true/>
	<key>NSHumanReadableCopyright</key><string>Nibble-IT</string>
</dict>
</plist>
EOF
	# the documentation inside the app, so it moves along to Applications (before signing)
	make_docs "$app/Contents/Resources/docs" || { fail mac "the documentation could not be made"; return; }

	# ad-hoc signature: required on Apple silicon; no Developer ID
	codesign --force --deep --sign - "$app" || { fail mac "codesign failed"; return; }

	local pkg="$out/pkg"
	mkdir -p "$pkg"
	mv "$app" "$pkg/"
	first_start "$pkg/FIRST_START.txt"
	cat >> "$pkg/FIRST_START.txt" <<'EOF'

macOS: the app is not signed with an Apple Developer ID. The first time,
macOS refuses to open it. Open System Settings > Privacy & Security and click
"Open Anyway" next to QNibbler (or, in Terminal:
xattr -dr com.apple.quarantine /Applications/QNibbler.app).
EOF
	local zipf="$DIST/$APP-$VERSION-macos-universal.zip"
	rm -f "$zipf"
	(cd "$pkg" && COPYFILE_DISABLE=1 ditto -c -k --norsrc . "$zipf") || { fail mac "zip failed"; return; }
	lipo -info "$pkg/$APP.app/Contents/MacOS/$APP"
	ok "$(basename "$zipf")"
}

# ---------------------------------------------------------------- Windows
build_windows() {
	say "Windows 64-bit"
	local out="$WORK/windows/$APP"
	mkdir -p "$out"
	local exe="$out/$APP.exe"
	if [ "$HOST" = "Darwin" ] || [ "$HOST" = "Linux" ]; then
		if have x86_64-w64-mingw32-gcc; then
			echo "Compiling windows/amd64 with MinGW-w64 ..."
			if ! CGO_ENABLED=1 GOOS=windows GOARCH=amd64 \
				CC=x86_64-w64-mingw32-gcc CXX=x86_64-w64-mingw32-g++ \
				go build -trimpath -ldflags "$LDFLAGS -H=windowsgui" -o "$exe" . ; then
				fail windows "compiling for windows/amd64 failed (see above)"
				return
			fi
		elif cross_engine >/dev/null; then
			fyne_cross windows "$exe" || return
		else
			skip windows "no MinGW-w64 (brew install mingw-w64) and fyne-cross cannot run: $CROSS_WHY"
			return
		fi
	elif have gcc; then
		# on Windows itself (Git Bash / MSYS2 with a MinGW-w64 gcc)
		echo "Compiling windows/amd64 ..."
		if ! CGO_ENABLED=1 go build -trimpath -ldflags "$LDFLAGS -H=windowsgui" -o "$exe" . ; then
			fail windows "compiling for windows/amd64 failed (see above)"
			return
		fi
	else
		skip windows "on Windows this needs a MinGW-w64 gcc (e.g. MSYS2) in the PATH"
		return
	fi
	copy_docs "$out" || { fail windows "the documentation could not be made"; return; }
	cat >> "$out/docs/FIRST_START.txt" <<'EOF'

Windows: unzip the folder anywhere and start QNibbler.exe. Windows may
show "Windows protected your PC" the first time (the program is not signed):
click "More info" and "Run anyway". QNibbler needs OpenGL 2.1; in a
virtual machine or over Remote Desktop without a graphics driver, put Mesa's
opengl32.dll next to QNibbler.exe.
The query library is shared in C:\ProgramData\QNibbler: give the users of
QNibbler Modify rights on that folder (by default a file made by one user can
only be read by the others).
EOF
	local zipf="$DIST/$APP-$VERSION-windows-amd64.zip"
	rm -f "$zipf"
	(cd "$WORK/windows" && zip -qrX "$zipf" "$APP") || { fail windows "zip failed"; return; }
	ok "$(basename "$zipf")"
}

# ---------------------------------------------------------------- Linux
build_linux() {
	say "Linux 64-bit (x86_64)"
	local out="$WORK/linux/$APP"
	mkdir -p "$out"
	local bin="$out/$APP"
	if [ "$HOST" = "Linux" ] && [ "$(uname -m)" = "x86_64" ]; then
		echo "Compiling linux/amd64 ..."
		if ! CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$LDFLAGS" -o "$bin" . ; then
			fail linux "compiling failed; are gcc and the X11/OpenGL headers installed? (sudo apt install gcc libgl1-mesa-dev xorg-dev)"
			return
		fi
	elif cross_engine >/dev/null; then
		fyne_cross linux "$bin" || return
	else
		skip linux "needs a Linux x86_64 machine, or fyne-cross on this Mac: $CROSS_WHY"
		return
	fi
	put_doc Icon.png "$out/$APP.png"
	# the icon in the sizes desktops look for (Icon.png is 1024x1024; a menu only
	# finds an icon in the folder of its real size)
	mkdir -p "$out/icons"
	local s
	for s in 512 256 128 64 48; do
		if command -v sips >/dev/null 2>&1; then
			sips -z $s $s Icon.png --out "$out/icons/$s.png" >/dev/null
		elif command -v magick >/dev/null 2>&1; then
			magick Icon.png -resize ${s}x${s} "$out/icons/$s.png"
		elif command -v convert >/dev/null 2>&1; then
			convert Icon.png -resize ${s}x${s} "$out/icons/$s.png"
		elif python3 -c "import PIL" >/dev/null 2>&1; then
			python3 -c "from PIL import Image; Image.open('Icon.png').resize(($s,$s), Image.LANCZOS).save('$out/icons/$s.png')"
		fi
	done
	if [ ! -f "$out/icons/256.png" ]; then
		echo "Note: no sips, ImageMagick or Python PIL to scale the icon; install.sh uses the 1024x1024 icon."
		rmdir "$out/icons" 2>/dev/null || true
	fi
	cat > "$out/$APP.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=$APP
Comment=PostgreSQL database browser and health report
Exec=$APP
Icon=$APP
Terminal=false
Categories=Development;Database;
EOF
	cat > "$out/install.sh" <<'EOF'
#!/bin/sh
# Installs QNibbler for this user (~/.local), or with sudo for everyone (/usr/local)
# with a shared data folder /var/lib/qnibbler for the query library. With sudo, the
# installing user becomes the owner and his primary group the group of the data
# folder, so every member of that group (e.g. the PostgreSQL admins) can use and
# change the shared queries.
set -e
cd "$(dirname "$0")"

# install_menu P: the icon in every size and the menu entry, under prefix P.
# The menu entry names the icon by its full path, so every desktop finds it.
install_menu() {
	H="$1/share/icons/hicolor"
	ICON="$H/1024x1024/apps/QNibbler.png"
	install -Dm644 QNibbler.png "$ICON"
	if [ -d icons ]; then
		for f in icons/*.png; do
			s="$(basename "$f" .png)"
			install -Dm644 "$f" "$H/${s}x${s}/apps/QNibbler.png"
		done
		ICON="$H/256x256/apps/QNibbler.png"
	fi
	mkdir -p "$1/share/applications"
	sed "s|^Icon=.*|Icon=$ICON|" QNibbler.desktop > "$1/share/applications/QNibbler.desktop"
	chmod 644 "$1/share/applications/QNibbler.desktop"
	# refresh the caches (not every system has these tools)
	command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -q -t -f "$H" >/dev/null 2>&1 || true
	command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database -q "$1/share/applications" >/dev/null 2>&1 || true
	command -v xdg-desktop-menu >/dev/null 2>&1 && xdg-desktop-menu forceupdate >/dev/null 2>&1 || true
}

# install_docs P: the documentation in P/share/doc/qnibbler, where Help > User manual
# looks for it (next to P/bin/QNibbler); an older version's documentation is replaced.
install_docs() {
	rm -rf "$1/share/doc/qnibbler"
	mkdir -p "$1/share/doc/qnibbler"
	cp -R docs/. "$1/share/doc/qnibbler/"
	chmod -R u=rwX,go=rX "$1/share/doc/qnibbler"
}

if [ "$(id -u)" != 0 ]; then
	P="$HOME/.local"
	install -Dm755 QNibbler "$P/bin/QNibbler"
	install_menu "$P"
	install_docs "$P"
	echo "Installed in $P for $(id -un) (start: QNibbler, or from the applications menu)."
	if [ ! -d /var/lib/qnibbler ]; then
		echo "No shared data folder /var/lib/qnibbler: the query library goes to ~/QNibbler."
		echo "To share it with your group, run: sudo ./install.sh"
	fi
	exit 0
fi

# with sudo: owner = the user who ran sudo, group = his primary group
U="${SUDO_USER:-root}"
G="$(id -gn "$U")"
P=/usr/local
D=/var/lib/qnibbler
install -Dm755 QNibbler "$P/bin/QNibbler"
install_menu "$P"
install_docs "$P"
echo "Installed in $P (start: QNibbler, or from the applications menu)."

if [ -d "$D" ]; then
	echo "Shared data folder $D already exists (owner $(stat -c %U:%G "$D"), $(stat -c %A "$D")): left as it is."
	if [ "$(stat -c %G "$D")" != "$G" ]; then
		echo "Its group is $(stat -c %G "$D"), not $G: members of $G cannot change its files. To share it with $G:"
		echo "  sudo chgrp -R $G $D && sudo chmod -R g+rwX $D && sudo find $D -type d -exec chmod g+s {} +"
	fi
else
	mkdir -p "$D"
	chown "$U:$G" "$D"
	chmod 2775 "$D" # setgid: new files get group $G
	if command -v setfacl >/dev/null 2>&1; then
		setfacl -d -m u::rwx,g::rwx,o::rx "$D" # new files stay group-writable, whatever the umask
	else
		echo "Note: setfacl (package acl) is not installed: QNibbler keeps its own files group-writable,"
		echo "but files you create or replace in $D by hand follow your umask (use umask 002)."
	fi
	echo "Shared data folder $D: owner $U, group $G; every member of $G can use and change"
	echo "the query library (add users with: usermod -aG $G <user>)."
fi
EOF
	chmod +x "$out/install.sh" "$bin"
	copy_docs "$out" || { fail linux "the documentation could not be made"; return; }
	cat >> "$out/docs/FIRST_START.txt" <<'EOF'

Linux: sudo ./install.sh installs for everyone and creates the shared data
folder /var/lib/qnibbler for your group; ./install.sh without sudo installs for
you only (query library in ~/QNibbler).
EOF
	local tarf="$DIST/$APP-$VERSION-linux-amd64.tar.xz"
	rm -f "$tarf"
	# no macOS or SELinux file attributes in the archive: GNU tar on Linux would warn
	# "Ignoring unknown extended header keyword" for each of them when unpacking
	local tarflags=""
	if tar --version 2>/dev/null | grep -qi bsdtar; then
		tarflags="--no-xattrs --no-mac-metadata --no-acls" # macOS tar
	elif tar --no-xattrs --version >/dev/null 2>&1; then
		tarflags="--no-xattrs" # GNU tar
	fi
	if ! (cd "$WORK/linux" && COPYFILE_DISABLE=1 tar $tarflags -cJf "$tarf" "$APP"); then
		fail linux "tar failed"
		return
	fi
	ok "$(basename "$tarf")"
}

# ---------------------------------------------------------------- QNReporter
# The report generator for servers: pure Go, so CGO_ENABLED=0 builds every
# platform from here, without MinGW or fyne-cross. One program and its README.
REP=QNReporter
build_reporter() {
	say "QNReporter (report generator): Linux amd64 + arm64, Windows, macOS"
	local out="$WORK/reporter" t os arch dir bin
	for t in linux/amd64 linux/arm64 windows/amd64 darwin/arm64 darwin/amd64; do
		os=${t%/*}
		arch=${t#*/}
		dir="$out/$os-$arch/$REP"
		mkdir -p "$dir/docs"
		bin="$dir/$REP"
		[ "$os" = windows ] && bin="$bin.exe"
		echo "Compiling $os/$arch ..."
		if ! CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "$LDFLAGS" -o "$bin" ./cmd/qnreporter; then
			fail reporter "compiling QNReporter for $os/$arch failed (see above)"
			return
		fi
		put_doc cmd/qnreporter/README.md "$dir/docs/README.md"
	done
	local tarflags=""
	if tar --version 2>/dev/null | grep -qi bsdtar; then
		tarflags="--no-xattrs --no-mac-metadata --no-acls"
	elif tar --no-xattrs --version >/dev/null 2>&1; then
		tarflags="--no-xattrs"
	fi
	for arch in amd64 arm64; do
		local tarf="$DIST/$REP-$VERSION-linux-$arch.tar.xz"
		rm -f "$tarf"
		(cd "$out/linux-$arch" && COPYFILE_DISABLE=1 tar $tarflags -cJf "$tarf" "$REP") || { fail reporter "tar failed"; return; }
		ok "$(basename "$tarf")"
	done
	local zipf="$DIST/$REP-$VERSION-windows-amd64.zip"
	rm -f "$zipf"
	(cd "$out/windows-amd64" && zip -qrX "$zipf" "$REP") || { fail reporter "zip failed"; return; }
	ok "$(basename "$zipf")"
	if ! have lipo; then
		skip "reporter macOS" "lipo (Xcode command line tools, on a Mac) is needed for the universal macOS program"
		return
	fi
	local mac="$out/macos/$REP"
	mkdir -p "$mac/docs"
	lipo -create -output "$mac/$REP" "$out/darwin-arm64/$REP/$REP" "$out/darwin-amd64/$REP/$REP" || { fail reporter "lipo failed"; return; }
	have codesign && codesign --force --sign - "$mac/$REP" # ad-hoc: required on Apple silicon
	put_doc cmd/qnreporter/README.md "$mac/docs/README.md"
	zipf="$DIST/$REP-$VERSION-macos-universal.zip"
	rm -f "$zipf"
	if have ditto; then
		(cd "$out/macos" && COPYFILE_DISABLE=1 ditto -c -k --norsrc --keepParent "$REP" "$zipf") || { fail reporter "zip failed"; return; }
	else
		(cd "$out/macos" && zip -qrX "$zipf" "$REP") || { fail reporter "zip failed"; return; }
	fi
	ok "$(basename "$zipf")"
}

# ---------------------------------------------------------------- fyne-cross (Docker/Podman)
# cross_engine prints docker or podman when fyne-cross can run; otherwise it
# returns 1 and CROSS_WHY says what is missing.
CROSS_WHY=""
cross_engine() {
	if ! have docker && ! have podman; then
		CROSS_WHY="no Docker or Podman"
		return 1
	fi
	if have docker && docker info >/dev/null 2>&1; then
		ENGINE=docker
	elif have podman && podman info >/dev/null 2>&1; then
		ENGINE=podman
	elif have podman; then
		CROSS_WHY="Podman is installed but its virtual machine is not running: podman machine init (once), then podman machine start"
		return 1
	else
		CROSS_WHY="Docker is installed but not running (start Docker Desktop)"
		return 1
	fi
	if ! have fyne-cross; then
		if [ -x "$(go env GOPATH)/bin/fyne-cross" ]; then
			PATH="$PATH:$(go env GOPATH)/bin"
		else
			CROSS_WHY="fyne-cross is not installed: go install github.com/fyne-io/fyne-cross@latest"
			return 1
		fi
	fi
	echo $ENGINE
}

# fyne_cross <windows|linux> <output file>
#
# The containers only see folders under the home folder (Podman/Docker on a
# Mac share /Users, not /Volumes), so the sources are copied to
# ~/.cache/qnibbler-cross first.
fyne_cross() {
	local os=$1 dest=$2 engine src
	engine=$(cross_engine) || { fail "$os" "$CROSS_WHY"; return 1; }
	src="$HOME/.cache/qnibbler-cross/$APP"
	rm -rf "$src" && mkdir -p "$src" || { fail "$os" "cannot create $src"; return 1; }
	if ! (cd "$ROOT" && COPYFILE_DISABLE=1 tar -cf - --exclude '._*' --exclude '.DS_Store' \
		--exclude './dist' --exclude './fyne-cross' --exclude '*.bak' --exclude './README.pdf' .) | (cd "$src" && tar -xf -); then
		fail "$os" "copying the sources to $src failed"
		return 1
	fi
	# fyne-cross does not pass -ldflags "-X main.version=..." on to the Go build, so
	# the program would show "<build/VERSION> (dev build)": set the version in the copy
	if ! sed "s/^var version = \"dev\"\$/var version = \"$VERSION\"/" "$src/version.go" > "$src/version.go.new" ||
		! grep -q "^var version = \"$VERSION\"\$" "$src/version.go.new"; then
		fail "$os" "cannot set version $VERSION in $src/version.go"
		return 1
	fi
	mv "$src/version.go.new" "$src/version.go"
	echo "Compiling $os/amd64 with fyne-cross ($engine) in $src ..."
	echo "(the first run downloads the build image, about 1-2 GB; on Apple silicon the build runs emulated and is slow)"
	if ! (cd "$src" && fyne-cross "$os" -engine "$engine" -arch=amd64 -app-id "$APP_ID" -icon Icon.png \
		-name "$APP" -app-version "$VERSION" -ldflags "-X=main.version=$VERSION" -env GOTOOLCHAIN=auto); then
		fail "$os" "fyne-cross failed (see above)"
		return 1
	fi
	local b="$src/fyne-cross/bin/$os-amd64/$APP"
	[ "$os" = windows ] && b="$b.exe"
	if [ ! -f "$b" ]; then
		fail "$os" "fyne-cross did not produce $b"
		return 1
	fi
	cp "$b" "$dest"
}

for t in $TARGETS; do
	case "$t" in
		mac | macos | darwin) build_mac ;;
		windows | win) build_windows ;;
		linux) build_linux ;;
		reporter | qnreporter) build_reporter ;;
		*) echo "Unknown target '$t' (use mac, windows, linux, reporter)"; exit 1 ;;
	esac
done

say "Summary for QNibbler $VERSION"
[ -n "$OK" ] && printf "Built in dist/:%b\n" "$OK"
[ -n "$SKIPPED" ] && printf "Skipped:%b\n" "$SKIPPED"
[ -n "$FAILED" ] && printf "Failed:%b\n" "$FAILED"
[ -z "$FAILED" ]
