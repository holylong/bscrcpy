package main

import (
	"errors"
	"os"
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"
)

func prepareDesktop()           {}
func configureMirror(*exec.Cmd) {}

var (
	getText     = user32.NewProc("GetWindowTextW")
	isVisible   = user32.NewProc("IsWindowVisible")
	isZoomed    = user32.NewProc("IsZoomed")
	isIconic    = user32.NewProc("IsIconic")
	getRect     = user32.NewProc("GetWindowRect")
	getStyle    = user32.NewProc("GetWindowLongPtrW")
	setStyle    = user32.NewProc("SetWindowLongPtrW")
	getParent   = user32.NewProc("GetParent")
	setParent   = user32.NewProc("SetParent")
	setPos      = user32.NewProc("SetWindowPos")
	show        = user32.NewProc("ShowWindow")
	cursor      = user32.NewProc("GetCursorPos")
	monitorAt   = user32.NewProc("MonitorFromPoint")
	monitorInfo = user32.NewProc("GetMonitorInfoW")
)

const (
	gwlStyle           = ^uintptr(15) // -16
	gwlExStyle         = ^uintptr(19) // -20
	wsChild            = 0x40000000
	wsPopup            = 0x80000000
	wsOverlappedWindow = 0x00cf0000
	wsClipSiblings     = 0x04000000
	wsVisible          = 0x10000000
	wsExTopmost        = 0x8
	swpFrameChanged    = 0x20
	swpNoActivate      = 0x10
	swpShowWindow      = 0x40
	swpHideWindow      = 0x80
)

type winRect struct{ left, top, right, bottom int32 }

type mirrorWindow struct {
	pid            int
	host, child    uintptr
	style, exStyle uintptr
	original       winRect
}

func (w *mirrorWindow) release() { *w = mirrorWindow{} }

func ownedBy(hwnd uintptr, pid int) bool {
	var owner uint32
	_, err := windows.GetWindowThreadProcessId(windows.HWND(hwnd), &owner)
	return err == nil && owner == uint32(pid)
}

// Allocate a single callback for all searches. SDL also creates hidden helper
// windows, so match both the process and the exact visible window title.
var findWindows = windows.NewCallback(func(hwnd uintptr, w *mirrorWindow) uintptr {
	var target *uintptr
	var title string
	switch {
	case ownedBy(hwnd, w.pid):
		target, title = &w.child, mirrorTitle
	case ownedBy(hwnd, os.Getpid()):
		target, title = &w.host, appTitle
	default:
		return 1
	}
	visible, _, _ := isVisible.Call(hwnd)
	if visible != 0 {
		var buf [128]uint16
		getText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if windows.UTF16ToString(buf[:]) == title {
			*target = hwnd
		}
	}
	return 1
})

func (w *mirrorWindow) attach() (bool, error) {
	if err := windows.EnumWindows(findWindows, unsafe.Pointer(w)); err != nil {
		return false, err
	}
	if w.host == 0 {
		w.child = 0
		return false, errors.New("找不到主窗口")
	}
	if w.child == 0 {
		return false, nil
	}
	id := w.child
	maximized, _, _ := isZoomed.Call(id)
	minimized, _, _ := isIconic.Call(id)
	if maximized != 0 || minimized != 0 {
		show.Call(id, 9 /* SW_RESTORE */)
	}
	if ok, _, err := getRect.Call(id, uintptr(unsafe.Pointer(&w.original))); ok == 0 {
		w.child = 0
		return false, err
	}
	w.style, _, _ = getStyle.Call(id, gwlStyle)
	w.exStyle, _, _ = getStyle.Call(id, gwlExStyle)
	// SetParent does not update WS_CHILD/WS_POPUP. Hide while switching the
	// non-client frame and converting from screen to client coordinates.
	show.Call(id, 0)
	style := w.style &^ (wsPopup | wsOverlappedWindow | wsVisible)
	setStyle.Call(id, gwlStyle, style|wsChild|wsClipSiblings)
	setStyle.Call(id, gwlExStyle, w.exStyle&^wsExTopmost)
	setParent.Call(id, w.host)
	if parent, _, _ := getParent.Call(id); parent != w.host {
		return false, errors.New("SetParent 未能嵌入投屏窗口")
	}
	return true, nil
}

func (w *mirrorWindow) embed(v Viewport) (bool, error) {
	flags := uintptr(swpNoActivate | swpShowWindow)
	if w.child == 0 {
		if ok, err := w.attach(); !ok {
			return false, err
		}
		flags |= swpFrameChanged
	} else if !ownedBy(w.child, w.pid) {
		return false, errors.New("投屏窗口已关闭")
	}
	if v.Hidden {
		flags = flags&^swpShowWindow | swpHideWindow
	}
	// Keep the SDL surface above the WebView2 sibling, not above other apps.
	ok, _, err := setPos.Call(w.child, 0, uintptr(v.X), uintptr(v.Y), uintptr(v.Width), uintptr(v.Height), flags)
	if ok == 0 {
		return false, err
	}
	return true, nil
}

// Work-area clamping keeps the title bar reachable on multi-monitor desktops,
// including monitors to the left of the primary display. Windows x64 passes
// the eight-byte POINT argument to MonitorFromPoint by value.
func dropPosition(width, height int32) (int32, int32, bool) {
	var p struct{ x, y int32 }
	if ok, _, _ := cursor.Call(uintptr(unsafe.Pointer(&p))); ok == 0 {
		return 0, 0, false
	}
	monitor, _, _ := monitorAt.Call(uintptr(uint32(p.x))|uintptr(uint32(p.y))<<32, 2)
	var info struct {
		size          uint32
		monitor, work winRect
		flags         uint32
	}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := monitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return 0, 0, false
	}
	r := info.work
	return max(r.left, min(p.x-width/2, r.right-width)), max(r.top, min(p.y-16, r.bottom-height)), true
}

func (w *mirrorWindow) detach(drop bool) error {
	id := w.child
	if id == 0 {
		return nil
	}
	if !ownedBy(id, w.pid) {
		return errors.New("投屏窗口已关闭")
	}
	r := w.original
	width, height := r.right-r.left, r.bottom-r.top
	if drop {
		if x, y, ok := dropPosition(width, height); ok {
			r.left, r.top = x, y
		}
	}
	show.Call(id, 0)
	setParent.Call(id, 0)
	if parent, _, _ := getParent.Call(id); parent == w.host {
		show.Call(id, 4 /* SW_SHOWNOACTIVATE */)
		return errors.New("SetParent 未能分离投屏窗口")
	}
	setStyle.Call(id, gwlStyle, w.style&^wsVisible)
	setStyle.Call(id, gwlExStyle, w.exStyle)
	after := ^uintptr(1) // HWND_NOTOPMOST
	if w.exStyle&wsExTopmost != 0 {
		after = ^uintptr(0) // HWND_TOPMOST
	}
	w.child = 0
	ok, _, err := setPos.Call(id, after, uintptr(r.left), uintptr(r.top), uintptr(width), uintptr(height), swpFrameChanged|swpShowWindow)
	if ok == 0 {
		show.Call(id, 5 /* SW_SHOW */)
		return err
	}
	return nil
}
