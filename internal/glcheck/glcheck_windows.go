//go:build windows

package glcheck

import (
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

// Problem prepares Mesa (see the package comment) and then checks OpenGL the
// way QNibbler's window will use it: a hidden 1×1 window, a pixel format with
// OpenGL, a context, and its version. It gives the text for the message box
// when OpenGL is missing or older than 2.1, and "" when all is well or when the
// check itself could not be done (then the window toolkit gets its own try).
//
// opengl32.dll is loaded by name, as the window toolkit does, so a Mesa
// opengl32.dll next to QNibbler.exe is the one that is checked.
func Problem() string {
	if _, set := os.LookupEnv("GALLIUM_DRIVER"); !set {
		_ = os.Setenv("GALLIUM_DRIVER", "llvmpipe")
	}
	version, renderer, known := probe()
	if !known || Enough(version) {
		return ""
	}
	return Message(version, renderer)
}

// Alert shows a Windows message box with an error icon.
func Alert(title, msg string) {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(msg)
	const mbIconError = 0x10
	_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbIconError)
}

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	opengl32 = syscall.NewLazyDLL("opengl32.dll")

	procLstrlenA         = kernel32.NewProc("lstrlenA")
	procRtlMoveMemory    = kernel32.NewProc("RtlMoveMemory")
	procMessageBoxW      = user32.NewProc("MessageBoxW")
	procCreateWindowExW  = user32.NewProc("CreateWindowExW")
	procDestroyWindow    = user32.NewProc("DestroyWindow")
	procGetDC            = user32.NewProc("GetDC")
	procReleaseDC        = user32.NewProc("ReleaseDC")
	procChoosePixelFmt   = gdi32.NewProc("ChoosePixelFormat")
	procSetPixelFormat   = gdi32.NewProc("SetPixelFormat")
	procWglCreateContext = opengl32.NewProc("wglCreateContext")
	procWglMakeCurrent   = opengl32.NewProc("wglMakeCurrent")
	procWglDeleteContext = opengl32.NewProc("wglDeleteContext")
	procGlGetString      = opengl32.NewProc("glGetString")
)

// pixelFormat is PIXELFORMATDESCRIPTOR (40 bytes).
type pixelFormat struct {
	Size                                        uint16
	Version                                     uint16
	Flags                                       uint32
	PixelType, ColorBits                        uint8
	RedBits, RedShift, GreenBits, GreenShift    uint8
	BlueBits, BlueShift, AlphaBits, AlphaShift  uint8
	AccumBits, AccumRed, AccumGreen, AccumBlue  uint8
	AccumAlpha, DepthBits, StencilBits, AuxBufs uint8
	LayerType, Reserved                         uint8
	LayerMask, VisibleMask, DamageMask          uint32
}

const (
	pfdDoubleBuffer  = 0x01
	pfdDrawToWindow  = 0x04
	pfdSupportOpenGL = 0x20
	glVendorRenderer = 0x1F01 // GL_RENDERER
	glVersion        = 0x1F02 // GL_VERSION
	wsPopup          = 0x80000000
)

// probe gives the OpenGL version and renderer. known is false when the check
// could not be done (no window or device context: not an OpenGL question);
// version is "" with known true when there is no OpenGL at all.
func probe() (version, renderer string, known bool) {
	runtime.LockOSThread() // an OpenGL context belongs to one thread
	defer runtime.UnlockOSThread()
	if opengl32.Load() != nil {
		return "", "", true // no opengl32.dll at all
	}
	class, _ := syscall.UTF16PtrFromString("STATIC")
	hwnd, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(class)), 0, wsPopup, 0, 0, 1, 1, 0, 0, 0, 0)
	if hwnd == 0 {
		return "", "", false
	}
	defer procDestroyWindow.Call(hwnd)
	hdc, _, _ := procGetDC.Call(hwnd)
	if hdc == 0 {
		return "", "", false
	}
	defer procReleaseDC.Call(hwnd, hdc)

	pfd := pixelFormat{Version: 1, Flags: pfdDrawToWindow | pfdSupportOpenGL | pfdDoubleBuffer, ColorBits: 32, DepthBits: 24}
	pfd.Size = uint16(unsafe.Sizeof(pfd))
	format, _, _ := procChoosePixelFmt.Call(hdc, uintptr(unsafe.Pointer(&pfd)))
	if format == 0 {
		return "", "", true
	}
	if ok, _, _ := procSetPixelFormat.Call(hdc, format, uintptr(unsafe.Pointer(&pfd))); ok == 0 {
		return "", "", true
	}
	ctx, _, _ := procWglCreateContext.Call(hdc)
	if ctx == 0 {
		return "", "", true
	}
	defer procWglDeleteContext.Call(ctx)
	if ok, _, _ := procWglMakeCurrent.Call(hdc, ctx); ok == 0 {
		return "", "", true
	}
	defer procWglMakeCurrent.Call(0, 0)
	return glString(glVersion), glString(glVendorRenderer), true
}

// glString reads a string of the current OpenGL context. The text belongs to
// OpenGL; it is copied into Go memory with lstrlenA and RtlMoveMemory.
func glString(name uintptr) string {
	p, _, _ := procGlGetString.Call(name)
	if p == 0 {
		return ""
	}
	n, _, _ := procLstrlenA.Call(p)
	if n == 0 {
		return ""
	}
	n = min(n, 512)
	buf := make([]byte, n)
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), p, n)
	return string(buf)
}
