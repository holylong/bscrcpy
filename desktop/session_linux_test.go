package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Exercise the same child-process boundary as the GUI without touching an ADB server.
func TestSession(t *testing.T) {
	c := &Controller{dir: t.TempDir()}
	t.Cleanup(c.shutdown)
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(c.dir, name), []byte("#!/bin/sh\n"+content), 0755); err != nil {
			t.Fatal(err)
		}
	}
	write("adb", `case "$1" in
	devices) echo 'List of devices attached'; echo 'Pixel 1 device model:Pixel_7'; echo 'other unauthorized';;
	connect) if [ "$2" = '192.168.1.2:5555' ]; then echo "connected to $2"; else echo "failed to connect to $2"; fi;;
	pair) read -r pin; if [ "$#" = 2 ] && [ "$pin" = '012345' ]; then echo "Successfully paired to $2"; else echo "$pin"; exit 1; fi;;
	esac`)
	write("scrcpy", `test "$1" = '--serial=Pixel 1' && test -x "$ADB" && test "$SCRCPY_SERVER_PATH" = "$PWD/scrcpy-server" || exit 1
	echo 'session-ready' >&2
	exec sleep 10`)
	if c.Connect("192.168.1.2:5555") != nil || c.Connect("192.168.1.3:5555") == nil {
		t.Fatal("adb connect should inspect output, not just exit status")
	}
	if c.Pair("192.168.1.2:12345", "012345") != nil || c.Pair("192.168.1.2:12345", "999999") == nil || strings.Contains(c.Log(), "999999") {
		t.Fatal("incorrect handling of pairing codes")
	}
	s := Settings{Bitrate: 8, Codec: "h264"}
	if c.Start("other", s) == nil || c.Start("missing", s) == nil {
		t.Fatal("device not ready")
	}
	if err := c.Start("Pixel 1", s); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for !strings.Contains(c.Log(), "session-ready") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if running, err := c.Running(); !running || err != nil || !strings.Contains(c.Log(), "session-ready") {
		t.Fatal(c.Log())
	}
	if c.Start("Pixel 1", s) == nil {
		t.Fatal("accepted concurrent start")
	}
	// A host without X11 must leave the existing standalone session usable.
	t.Setenv("GDK_BACKEND", "wayland")
	area := Viewport{Y: 57, Width: 1024, Height: 626}
	if ok, err := c.Embed(area); ok || err == nil || !strings.Contains(err.Error(), "独立窗口") {
		t.Fatalf("missing standalone fallback: %v, %v", ok, err)
	}
	if err := c.Detach(true); err != nil {
		t.Fatal(err)
	}
	if running, err := c.Running(); !running || err != nil {
		t.Fatal("failed embed interrupted the mirror")
	}
	c.Stop()
	if ready, err := c.Embed(area); ready || err != nil || c.window.pid != 0 {
		t.Fatal("stale layout callback after stop")
	}
	if running, err := c.Running(); running || err != nil {
		t.Fatal("failed to stop session")
	}
	write("scrcpy", "exit 2")
	if err := c.Start("Pixel 1", s); err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.done:
	case <-time.After(3 * time.Second):
		t.Fatal("did not notice disconnect")
	}
	if running, err := c.Running(); running || err == nil || !strings.Contains(err.Error(), "断开") {
		t.Fatal("unexpected disconnect status")
	}
}
