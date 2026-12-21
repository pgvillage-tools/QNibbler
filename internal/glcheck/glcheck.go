// Package glcheck checks, before QNibbler opens its window, that the computer
// can give it the OpenGL 2.1 that its window (Fyne) needs. Without it Fyne logs
// an error nobody sees and keeps running without a window; QNibbler instead
// says why in a message box and stops. This happens on virtual desktops without
// 3D graphics (Citrix, Omnissa Horizon, Remote Desktop), where Windows offers
// only its own OpenGL 1.1 ("GDI Generic").
//
// On Windows it also makes Mesa's software OpenGL work when its DLLs are put
// next to QNibbler.exe: Mesa's default driver (d3d12) crashes on a desktop
// without a graphics card, so llvmpipe is chosen unless GALLIUM_DRIVER is set.
//
// Only the Go standard library is used. On macOS and Linux the check is not
// needed and does nothing.
package glcheck

import (
	"fmt"
	"strconv"
	"strings"
)

// The OpenGL version QNibbler's window needs.
const (
	NeedMajor = 2
	NeedMinor = 1
)

// ParseVersion reads the start of an OpenGL version string, e.g. "1.1.0",
// "4.5 (Compatibility Profile) Mesa 26.3.2" or "OpenGL ES 3.2 …".
func ParseVersion(s string) (major, minor int, ok bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "OpenGL ES-CM ")
	s = strings.TrimPrefix(s, "OpenGL ES-CL ")
	s = strings.TrimPrefix(s, "OpenGL ES ")
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		s = s[:i]
	}
	parts := strings.SplitN(s, ".", 3)
	if len(parts) < 2 {
		return 0, 0, false
	}
	var err error
	if major, err = strconv.Atoi(parts[0]); err != nil {
		return 0, 0, false
	}
	if minor, err = strconv.Atoi(parts[1]); err != nil {
		return 0, 0, false
	}
	return major, minor, true
}

// Enough reports whether an OpenGL version string is at least 2.1. A version
// that cannot be read counts as enough: only a known shortfall stops QNibbler.
func Enough(version string) bool {
	major, minor, ok := ParseVersion(version)
	if !ok {
		return true
	}
	return major > NeedMajor || (major == NeedMajor && minor >= NeedMinor)
}

// Message is the text of the message box: what was found, why it happens and
// the two ways out. version and renderer are empty when there is no OpenGL at
// all (no pixel format or context could be made).
func Message(version, renderer string) string {
	found := "no OpenGL at all"
	if strings.TrimSpace(version) != "" {
		found = "only OpenGL " + strings.TrimSpace(version)
		if r := strings.TrimSpace(renderer); r != "" {
			found += " (" + r + ")"
		}
	}
	return fmt.Sprintf("QNibbler cannot draw its window: it needs OpenGL %d.%d, and this computer offers %s.\n\n"+
		"This is usual on a virtual desktop without 3D graphics (Citrix, Omnissa Horizon, Remote Desktop).\n\n"+
		"There are two ways out:\n"+
		"• ask the administrator to switch on 3D rendering for the virtual desktop, or\n"+
		"• put Mesa's software OpenGL next to QNibbler.exe: the files opengl32.dll and libgallium_wgl.dll "+
		"from the x64 folder of mesa-dist-win (github.com/pal1000/mesa-dist-win, the release-msvc download).\n\n"+
		"The user manual explains both: docs\\MANUAL.html, chapter Getting started, "+
		"Virtual desktops without 3D graphics.", NeedMajor, NeedMinor, found)
}
