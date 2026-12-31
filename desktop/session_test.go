package main

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestParseDevices(t *testing.T) {
	output := `* daemon started successfully
List of devices attached
A device 2   device usb:2-1 product:panther model:Pixel_7 transport_id:1
127.0.0.1:5555 offline transport_id:2
ABC unauthorized
???????????? no permissions; missing udev rules
adb server version (40) doesn't match this client (41); killing...
`
	want := []Device{
		{"A device 2", "Pixel 7", "device"}, {"127.0.0.1:5555", "", "offline"},
		{"ABC", "", "unauthorized"}, {"????????????", "", "no permissions"},
	}
	if got := parseDevices(strings.ReplaceAll(output, "\n", "\r\n")); !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected devices: %#v", got)
	}
	if got := parseDevices("List of devices attached\n\n"); got == nil || len(got) != 0 {
		t.Fatalf("empty device list should be an array, got %#v", got)
	}
}

func TestWirelessInput(t *testing.T) {
	for _, addr := range []string{"", "192.168.1.1:0", "10.0.0.1:65536", "999.0.1.1:123", "-s", "127.0.0.1:5555;foo", "localhost:8080"} {
		if validAddress(addr) {
			t.Errorf("invalid address accepted: %q", addr)
		}
	}
	if !validAddress("192.168.0.14:40531") || !pairingCode.MatchString("000012") || pairingCode.MatchString("12\n345") {
		t.Fatal("invalid wireless input validation")
	}
}

func TestViewport(t *testing.T) {
	if !(Viewport{Y: 114, Width: 2048, Height: 1252, Hidden: true}).valid() {
		t.Fatal("rejected scaled viewport behind a dialog")
	}
	for _, area := range []Viewport{
		{}, {X: -1, Width: 640, Height: 480}, {Y: -1, Width: 640, Height: 480},
		{Width: 640, Height: 0}, {Width: 32768, Height: 1}, {Y: 1, Width: 1, Height: 32767},
	} {
		if area.valid() {
			t.Errorf("accepted out-of-bounds viewport: %+v", area)
		}
	}
}

func TestArguments(t *testing.T) {
	s := Settings{Size: 1920, FPS: 60, Bitrate: 8, Codec: "h264", Top: true}
	args, err := s.arguments("a b & c")
	want := []string{"--serial=a b & c", "--video-codec=h264", "--video-bit-rate=8M", "--max-size=1920", "--max-fps=60", "--no-audio", "--no-control", "--always-on-top"}
	if err != nil || !slices.Equal(args, want) {
		t.Fatalf("args=%q err=%v", args, err)
	}
	s.ScreenOff = true
	if _, err := s.arguments("abc"); err == nil {
		t.Fatal("screen-off requires control")
	}
	s.Size, s.FPS, s.Audio, s.Control, s.Top = 0, 0, true, true, false
	args, err = s.arguments("abc")
	if err != nil || !slices.Equal(args, []string{"--serial=abc", "--video-codec=h264", "--video-bit-rate=8M", "--turn-screen-off"}) {
		t.Fatalf("unlimited: %v %v", args, err)
	}
	s.Codec = "h264 --record=out"
	if _, err := s.arguments("abc"); err == nil {
		t.Fatal("unexpected codec accepted")
	}
}
