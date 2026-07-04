package console

import (
	"os"
	"sync"
	"syscall"
)

var (
	kernel32                  = syscall.NewLazyDLL("kernel32.dll")
	procAllocConsole          = kernel32.NewProc("AllocConsole")
	procFreeConsole           = kernel32.NewProc("FreeConsole")
	procSetConsoleCtrlHandler = kernel32.NewProc("SetConsoleCtrlHandler")
	procGetConsoleWindow      = kernel32.NewProc("GetConsoleWindow")
	user32                    = syscall.NewLazyDLL("user32.dll")
	procShowWindow            = user32.NewProc("ShowWindow")
)

const (
	CTRL_C_EVENT     = 0
	CTRL_BREAK_EVENT = 1
	CTRL_CLOSE_EVENT = 2
	SW_HIDE          = 0
	SW_SHOW          = 5
	SW_RESTORE       = 9
)

var (
	onCloseHandler func()
	once           sync.Once
)

func init() {
	once.Do(func() {
		handler := syscall.NewCallback(func(ctrlType uintptr) uintptr {
			switch uint32(ctrlType) {
			case CTRL_CLOSE_EVENT, CTRL_C_EVENT, CTRL_BREAK_EVENT:
				if onCloseHandler != nil {
					go onCloseHandler()
				}
				procFreeConsole.Call()
				return 1
			}
			return 0
		})
		procSetConsoleCtrlHandler.Call(handler, 1)
	})
}

func SetOnClose(handler func()) {
	onCloseHandler = handler
}

func Alloc() {
	hwnd, _, _ := procGetConsoleWindow.Call()
	if hwnd != 0 {
		procShowWindow.Call(hwnd, SW_RESTORE)
		return
	}

	ret, _, _ := procAllocConsole.Call()
	if ret == 0 {
		return
	}

	conin, err := os.OpenFile("CONIN$", os.O_RDONLY, 0)
	if err == nil {
		os.Stdin = conin
	}
	conout, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0)
	if err == nil {
		os.Stdout = conout
		os.Stderr = conout
	}
}

func Free() {
	procFreeConsole.Call()
}

func Show() {
	hwnd, _, _ := procGetConsoleWindow.Call()
	if hwnd != 0 {
		procShowWindow.Call(hwnd, SW_RESTORE)
	}
}

func Hide() {
	hwnd, _, _ := procGetConsoleWindow.Call()
	if hwnd != 0 {
		procShowWindow.Call(hwnd, SW_HIDE)
	}
}

func HasConsole() bool {
	hwnd, _, _ := procGetConsoleWindow.Call()
	return hwnd != 0
}
