package main

import (
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const suffix = ".exe"

func configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}

var user32 = windows.NewLazySystemDLL("user32.dll")
var windowPID = user32.NewProc("GetWindowThreadProcessId")
var postMessage = user32.NewProc("PostMessageW")

// Only close windows belonging to our own scrcpy process, never other mirrors.
var closeWindow = windows.NewCallback(func(hwnd, target uintptr) uintptr {
	var pid uint32
	windowPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if uintptr(pid) == target {
		postMessage.Call(hwnd, 0x0010 /* WM_CLOSE */, 0, 0)
	}
	return 1
})

func requestClose(p *os.Process) {
	user32.NewProc("EnumWindows").Call(closeWindow, uintptr(p.Pid))
}
