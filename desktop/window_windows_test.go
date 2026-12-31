package main

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Use real top-level HWNDs from separate processes, without WebView2 or ADB.
// Opt in on an interactive Windows desktop (or Wine under Xvfb).
func TestWindowSwitch(t *testing.T) {
	mode := os.Getenv("BSCRCPY_WINDOW_TEST")
	if mode != "1" && mode != "child" {
		t.Skip("set BSCRCPY_WINDOW_TEST=1 to exercise native windows")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	title := appTitle
	if mode == "child" {
		title = mirrorTitle
	}
	class := windows.StringToUTF16Ptr("STATIC")
	name := windows.StringToUTF16Ptr(title)
	hwnd, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)),
		uintptr(unsafe.Pointer(name)), wsOverlappedWindow|wsVisible, 50, 50, 400, 500, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatal(err)
	}
	defer user32.NewProc("DestroyWindow").Call(hwnd)
	var msg [6]uintptr // MSG on x64
	dispatch := user32.NewProc("DispatchMessageW")
	if mode == "child" {
		for {
			if ok, _, _ := user32.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0); int32(ok) <= 0 {
				break
			}
			dispatch.Call(uintptr(unsafe.Pointer(&msg)))
			if alive, _, _ := user32.NewProc("IsWindow").Call(hwnd); alive == 0 {
				break
			}
		}
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWindowSwitch$")
	cmd.Env = append(cmd.Environ(), "BSCRCPY_WINDOW_TEST=child")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	w := mirrorWindow{pid: cmd.Process.Pid}
	area := Viewport{Y: 50, Width: 380, Height: 315}
	for {
		ok, err := w.embed(area)
		if err != nil || ctx.Err() != nil {
			t.Fatalf("embed: %v (context: %v)", err, ctx.Err())
		}
		if ok {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	id := w.child
	if parent, _, _ := getParent.Call(id); parent != hwnd {
		t.Fatal("wrong host window")
	}
	area.Hidden = true
	if ok, err := w.embed(area); !ok || err != nil {
		t.Fatal("hide:", err)
	}
	if visible, _, _ := isVisible.Call(id); visible != 0 {
		t.Fatal("child obscures dialog")
	}
	area.Hidden = false
	area.Height = 240
	if ok, err := w.embed(area); !ok || err != nil {
		t.Fatal("resize:", err)
	}
	var r winRect
	getRect.Call(id, uintptr(unsafe.Pointer(&r)))
	if r.bottom-r.top != 240 || r.right-r.left != 380 {
		t.Fatalf("bad child bounds: %+v", r)
	}
	if err := w.detach(true); err != nil {
		t.Fatal(err)
	}
	if parent, _, _ := getParent.Call(id); parent != 0 {
		t.Fatal("not a top-level window after drop")
	}
	if style, _, _ := getStyle.Call(id, gwlStyle); style&wsChild != 0 || style&wsOverlappedWindow != wsOverlappedWindow {
		t.Fatalf("window decorations not restored: %x", style)
	}
	if ok, err := w.embed(area); !ok || err != nil || w.child != id {
		t.Fatal("re-embed:", err)
	}
	w.requestClose(cmd.Process)
	// Unlike a blocking Wait on the host thread, Wails keeps pumping messages
	// during Stop. Child destruction sends synchronous notifications to it.
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	peek := user32.NewProc("PeekMessageW")
	for {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal("WM_CLOSE:", err)
			}
			return
		default:
			if ok, _, _ := peek.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1); ok != 0 {
				dispatch.Call(uintptr(unsafe.Pointer(&msg)))
			} else {
				time.Sleep(time.Millisecond)
			}
		}
	}
}
