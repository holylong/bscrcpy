package main

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/jezek/xgb"
	x "github.com/jezek/xgb/xproto"
)

// A native Wayland surface cannot be reparented. Prefer XWayland when it is
// available, but respect an explicitly chosen GTK backend.
func prepareDesktop() {
	if os.Getenv("DISPLAY") != "" && os.Getenv("GDK_BACKEND") == "" {
		_ = os.Setenv("GDK_BACKEND", "x11,wayland")
	}
}

func useX11() bool {
	return os.Getenv("DISPLAY") != "" && strings.HasPrefix(os.Getenv("GDK_BACKEND"), "x11")
}

func configureMirror(cmd *exec.Cmd) {
	if useX11() {
		cmd.Env = append(cmd.Env, "SDL_VIDEO_DRIVER=x11,wayland")
	}
}

type mirrorWindow struct {
	pid                            int
	conn                           *xgb.Conn
	root, host, child, focusProxy  x.Window
	pidAtom, nameAtom, clientsAtom x.Atom
	stateAtom, aboveAtom           x.Atom
	above                          bool
	original                       Viewport
}

func (w *mirrorWindow) release() {
	if w.conn != nil {
		w.conn.Close()
	}
	*w = mirrorWindow{}
}

func (w *mirrorWindow) connect() error {
	if !useX11() {
		return errors.New("内嵌投屏需要 X11 或 XWayland")
	}
	conn, err := xgb.NewConn()
	if err != nil {
		return err
	}
	w.root = x.Setup(conn).DefaultScreen(conn).Root
	for name, dest := range map[string]*x.Atom{
		"_NET_WM_PID": &w.pidAtom, "_NET_WM_NAME": &w.nameAtom, "_NET_CLIENT_LIST": &w.clientsAtom,
		"_NET_WM_STATE": &w.stateAtom, "_NET_WM_STATE_ABOVE": &w.aboveAtom,
	} {
		atom, err := x.InternAtom(conn, false, uint16(len(name)), name).Reply()
		if err != nil {
			conn.Close()
			return err
		}
		*dest = atom.Atom
	}
	w.conn = conn
	return nil
}

func (w *mirrorWindow) property(id x.Window, prop x.Atom, length uint32) []byte {
	p, err := x.GetProperty(w.conn, false, id, prop, x.AtomAny, 0, length).Reply()
	if err != nil {
		return nil // a window may disappear between enumeration and lookup
	}
	return p.Value
}

func (w *mirrorWindow) matches(id x.Window, pid int, title string) bool {
	owner := w.property(id, w.pidAtom, 1)
	return len(owner) == 4 && xgb.Get32(owner) == uint32(pid) &&
		string(w.property(id, w.nameAtom, 64)) == title
}

// A window manager normally wraps each client in a frame. Use the EWMH
// client list for the actual client IDs; without a WM they are root children.
func (w *mirrorWindow) find(pid int, title string) x.Window {
	clients := w.property(w.root, w.clientsAtom, 16384)
	if len(clients) == 0 {
		tree, err := x.QueryTree(w.conn, w.root).Reply()
		if err == nil {
			for _, id := range tree.Children {
				if w.matches(id, pid, title) {
					return id
				}
			}
		}
	}
	for len(clients) >= 4 {
		id := x.Window(xgb.Get32(clients))
		if w.matches(id, pid, title) {
			return id
		}
		clients = clients[4:]
	}
	return 0
}

func (w *mirrorWindow) isAbove(id x.Window) bool {
	states := w.property(id, w.stateAtom, 64)
	for len(states) >= 4 {
		if x.Atom(xgb.Get32(states)) == w.aboveAtom {
			return true
		}
		states = states[4:]
	}
	return false
}

func (w *mirrorWindow) attach() (bool, error) {
	if w.conn == nil {
		if err := w.connect(); err != nil {
			return false, err
		}
	}
	if w.host == 0 {
		w.host = w.find(os.Getpid(), appTitle)
		if w.host == 0 {
			return false, errors.New("找不到主窗口")
		}
	}
	id := w.find(w.pid, mirrorTitle)
	if id == 0 {
		return false, nil
	}
	c := w.conn
	attr, err := x.GetWindowAttributes(c, id).Reply()
	if err != nil || attr.MapState != x.MapStateViewable {
		return false, err
	}
	geo, err := x.GetGeometry(c, x.Drawable(id)).Reply()
	if err != nil {
		return false, err
	}
	pos, err := x.TranslateCoordinates(c, id, w.root, 0, 0).Reply()
	if err != nil {
		return false, err
	}
	w.original = Viewport{X: int(pos.DstX), Y: int(pos.DstY), Width: int(geo.Width), Height: int(geo.Height)}
	w.above = w.isAbove(id)

	// Let the WM withdraw the client first, otherwise it can reparent it back
	// to the root on receipt of the asynchronous UnmapNotify.
	if err := x.UnmapWindowChecked(c, id).Check(); err != nil {
		return false, err
	}
	defer x.MapWindow(c, id)
	deadline := time.Now().Add(400 * time.Millisecond)
	for {
		tree, err := x.QueryTree(c, id).Reply()
		if err != nil {
			return false, err
		}
		if tree.Parent == w.root {
			break
		}
		if time.Now().After(deadline) {
			return false, errors.New("窗口管理器未释放投屏窗口")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := x.ReparentWindowChecked(c, id, w.host, 0, 0).Check(); err != nil {
		return false, err
	}
	w.child = id
	return true, nil
}

func (w *mirrorWindow) move(v Viewport) error {
	return x.ConfigureWindowChecked(w.conn, w.child,
		x.ConfigWindowX|x.ConfigWindowY|x.ConfigWindowWidth|x.ConfigWindowHeight|x.ConfigWindowStackMode,
		[]uint32{uint32(v.X), uint32(v.Y), uint32(v.Width), uint32(v.Height), x.StackModeAbove}).Check()
}

func (w *mirrorWindow) embed(v Viewport) (bool, error) {
	if w.child == 0 {
		if ok, err := w.attach(); !ok {
			return false, err
		}
	}
	geo, err := x.GetGeometry(w.conn, x.Drawable(w.child)).Reply()
	if err != nil {
		return false, err
	}
	if v.Hidden {
		// Clip behind the host during HTML dialogs without minimizing SDL.
		v.Y = -v.Height
	}
	if int(geo.X) != v.X || int(geo.Y) != v.Y || int(geo.Width) != v.Width || int(geo.Height) != v.Height {
		if err := w.move(v); err != nil {
			return false, err
		}
	}
	w.syncFocus(v.Hidden)
	return true, nil
}

func (w *mirrorWindow) syncFocus(hidden bool) {
	// GTK normally gives focus to a tiny proxy child, not the top-level
	// window. Only hand off focus when it already belongs to this host.
	focus, err := x.GetInputFocus(w.conn).Reply()
	if err != nil || focus.Focus <= x.InputFocusPointerRoot {
		return
	}
	if focus.Focus == w.child {
		if hidden {
			target := w.focusProxy
			if target == 0 {
				target = w.host
			}
			_ = x.SetInputFocusChecked(w.conn, x.InputFocusParent, target, x.TimeCurrentTime).Check()
		}
		return
	}
	if hidden {
		return
	}
	if focus.Focus != w.host {
		tree, err := x.QueryTree(w.conn, focus.Focus).Reply()
		if err != nil || tree.Parent != w.host {
			return
		}
	}
	w.focusProxy = focus.Focus
	_ = x.SetInputFocusChecked(w.conn, x.InputFocusParent, w.child, x.TimeCurrentTime).Check()
}

// A WM is free to ignore the reparent coordinates of a newly mapped client
// unless WM_NORMAL_HINTS marks its position as user-specified (ICCCM 4.1.2.3).
func (w *mirrorWindow) hintPosition(v Viewport) {
	const usPosition = 1
	hints := w.property(w.child, x.AtomWmNormalHints, 18)
	if len(hints) < 18*4 {
		hints = append(hints, make([]byte, 18*4-len(hints))...)
	}
	xgb.Put32(hints, xgb.Get32(hints)|usPosition)
	xgb.Put32(hints[4:], uint32(v.X))
	xgb.Put32(hints[8:], uint32(v.Y))
	x.ChangeProperty(w.conn, x.PropModeReplace, w.child, x.AtomWmNormalHints, x.AtomWmSizeHints, 32, 18, hints)
}

func (w *mirrorWindow) detach(drop bool) error {
	if w.child == 0 {
		return nil
	}
	c := w.conn
	if !w.matches(w.child, w.pid, mirrorTitle) {
		return errors.New("投屏窗口已关闭")
	}
	v := w.original
	if drop {
		if pos, err := x.QueryPointer(c, w.root).Reply(); err == nil {
			screen := x.Setup(c).DefaultScreen(c)
			v.X = max(0, min(int(pos.RootX)-v.Width/2, int(screen.WidthInPixels)-v.Width))
			v.Y = max(32, min(int(pos.RootY), int(screen.HeightInPixels)-v.Height))
		}
	}
	if err := x.UnmapWindowChecked(c, w.child).Check(); err != nil {
		return err
	}
	defer x.MapWindow(c, w.child)
	if err := w.move(v); err != nil {
		return err
	}
	if err := x.ReparentWindowChecked(c, w.child, w.root, int16(v.X), int16(v.Y)).Check(); err != nil {
		return err
	}
	w.hintPosition(v)
	// Window managers normally clear _NET_WM_STATE on withdrawal. Restore
	// the standalone pin before mapping, without copying stale focus flags.
	if w.above && !w.isAbove(w.child) {
		above := make([]byte, 4)
		xgb.Put32(above, uint32(w.aboveAtom))
		x.ChangeProperty(c, x.PropModeAppend, w.child, w.stateAtom, x.AtomAtom, 32, 1, above)
	}
	w.child = 0
	return nil
}
