package main

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type Settings struct {
	Size      int    `json:"size"`
	FPS       int    `json:"fps"`
	Bitrate   int    `json:"bitrate"`
	Codec     string `json:"codec"`
	Audio     bool   `json:"audio"`
	Control   bool   `json:"control"`
	Top       bool   `json:"top"`
	ScreenOff bool   `json:"screenOff"`
}

func (s Settings) arguments(serial string) ([]string, error) {
	if serial == "" || !slices.Contains([]int{0, 1024, 1280, 1600, 1920, 2560}, s.Size) ||
		!slices.Contains([]int{0, 24, 30, 60, 90, 120}, s.FPS) ||
		!slices.Contains([]int{2, 4, 8, 12, 16, 24, 32}, s.Bitrate) ||
		!slices.Contains([]string{"h264", "h265", "av1"}, s.Codec) || s.ScreenOff && !s.Control {
		return nil, errors.New("投屏参数无效，请恢复默认设置后重试")
	}
	args := []string{"--serial=" + serial, "--video-codec=" + s.Codec, fmt.Sprintf("--video-bit-rate=%dM", s.Bitrate)}
	if s.Size > 0 {
		args = append(args, fmt.Sprintf("--max-size=%d", s.Size))
	}
	if s.FPS > 0 {
		args = append(args, fmt.Sprintf("--max-fps=%d", s.FPS))
	}
	if !s.Audio {
		args = append(args, "--no-audio")
	}
	if !s.Control {
		args = append(args, "--no-control")
	}
	if s.Top {
		args = append(args, "--always-on-top")
	}
	if s.ScreenOff {
		args = append(args, "--turn-screen-off")
	}
	return args, nil
}

// Only keep a bounded, in-memory tail. Child output may include device IDs.
type logTail struct {
	mu   sync.Mutex
	data []byte
}

func (l *logTail) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.data = append(l.data, p...)
	if len(l.data) > 32768 {
		l.data = l.data[len(l.data)-32768:]
	}
	return len(p), nil
}

func (l *logTail) add(message string) {
	fmt.Fprintf(l, "[%s] %s\n", time.Now().Format("15:04:05"), strings.TrimSpace(message))
}

type Controller struct {
	dir      string
	log      logTail
	mu       sync.Mutex
	cmd      *exec.Cmd
	window   mirrorWindow
	done     chan struct{}
	stopping bool
	closed   bool
	failure  string
}

func (c *Controller) Log() string {
	c.log.mu.Lock()
	defer c.log.mu.Unlock()
	return string(c.log.data)
}

func (c *Controller) Start(serial string, settings Settings) error {
	args, err := settings.arguments(serial)
	if err != nil {
		return err
	}
	devices, err := c.Devices()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(devices, func(d Device) bool { return d.Serial == serial && d.State == "device" }) {
		return errors.New("所选设备已离线或未授权，请重新连接并在手机上允许调试")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.cmd != nil {
		return errors.New("请先结束当前投屏")
	}
	// Let SDL letterbox the video. Keep normal window decorations at launch
	// so a failed embed still leaves a usable standalone window.
	args = append(args, "--window-title="+mirrorTitle, "--no-window-aspect-ratio-lock", "--background-color=101624")
	cmd := exec.Command(filepath.Join(c.dir, "scrcpy"+suffix), args...)
	cmd.Dir = c.dir
	cmd.Env = append(cmd.Environ(), "ADB="+filepath.Join(c.dir, "adb"+suffix),
		"SCRCPY_SERVER_PATH="+filepath.Join(c.dir, "scrcpy-server"))
	cmd.Stdout, cmd.Stderr = &c.log, &c.log
	cmd.WaitDelay = time.Second
	configure(cmd)
	configureMirror(cmd)
	c.log.add("启动 scrcpy · " + strings.Join(args, " "))
	if err := cmd.Start(); err != nil {
		c.log.add(err.Error())
		return errors.New("无法启动 scrcpy，请查看运行日志")
	}
	c.cmd, c.done = cmd, make(chan struct{})
	c.window = mirrorWindow{pid: cmd.Process.Pid}
	c.failure, c.stopping = "", false
	go func() {
		err := cmd.Wait()
		c.mu.Lock()
		defer c.mu.Unlock()
		if err != nil && !c.stopping {
			c.failure = "投屏异常结束，请检查连接或查看运行日志"
			if cmd.ProcessState.ExitCode() == 2 {
				c.failure = "设备已断开连接"
			}
			c.log.add(c.failure + ": " + err.Error())
		} else {
			c.log.add("投屏已结束")
		}
		c.window.release()
		c.cmd = nil
		close(c.done)
	}()
	return nil
}

func (c *Controller) Running() (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failure != "" {
		return false, errors.New(c.failure)
	}
	return c.cmd != nil, nil
}

func (c *Controller) Stop() {
	c.mu.Lock()
	cmd, done := c.cmd, c.done
	if cmd == nil {
		c.mu.Unlock()
		return
	}
	c.stopping = true
	c.window.requestClose(cmd.Process)
	c.mu.Unlock()
	select {
	case <-done:
	case <-time.After(2500 * time.Millisecond):
		_ = cmd.Process.Kill()
		<-done
	}
}

func (c *Controller) shutdown() {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	c.Stop()
}
