package term

import (
	"runtime"
	"syscall"
	"unsafe"
)

var enabled = false

// ANSI color codes
const (
	Reset  = "\x1b[0m"
	Red    = "\x1b[31m"
	Green  = "\x1b[32m"
	Yellow = "\x1b[33m"
	Blue   = "\x1b[34m"
	Cyan   = "\x1b[36m"
)

// Init tries to enable ANSI escape processing on Windows. Call once at start.
func Init() {
	if runtime.GOOS != "windows" {
		enabled = true
		return
	}
	// Enable Virtual Terminal Processing on Windows consoles for stdout and stderr.
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	procGetStdHandle := kernel32.NewProc("GetStdHandle")
	procGetConsoleMode := kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode := kernel32.NewProc("SetConsoleMode")

	const ENABLE_VIRTUAL_TERMINAL_PROCESSING = 0x0004

	tryEnable := func(stdHandle int) bool {
		h, _, err := procGetStdHandle.Call(uintptr(stdHandle))
		if h == 0 || h == ^uintptr(0) || err != nil {
			return false
		}
		var mode uint32
		r, _, err := procGetConsoleMode.Call(h, uintptr(unsafe.Pointer(&mode)))
		if r == 0 || err != nil {
			return false
		}
		mode |= ENABLE_VIRTUAL_TERMINAL_PROCESSING
		r, _, err = procSetConsoleMode.Call(h, uintptr(mode))
		if r == 0 || err != nil {
			return false
		}
		return true
	}

	// STD_OUTPUT_HANDLE = -11, STD_ERROR_HANDLE = -12
	okOut := tryEnable(syscall.STD_OUTPUT_HANDLE)
	okErr := tryEnable(syscall.STD_ERROR_HANDLE)
	enabled = okOut || okErr
}

// Color wraps the input string with the given ANSI color if supported.
func Color(code, s string) string {
	if !enabled {
		return s
	}
	return code + s + Reset
}
