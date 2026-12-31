package main

import "errors"

const mirrorTitle = "Bscrcpy · 投屏画面"

// Viewport is relative to the host client area, in physical pixels. No native
// handle or process ID is accepted from the WebView.
type Viewport struct {
	X      int  `json:"x"`
	Y      int  `json:"y"`
	Width  int  `json:"width"`
	Height int  `json:"height"`
	Hidden bool `json:"hidden"`
}

func (v Viewport) valid() bool {
	return v.X >= 0 && v.Y >= 0 && v.Width > 0 && v.Height > 0 &&
		v.X <= 32767-v.Width && v.Y <= 32767-v.Height
}

// Embed returns false without error until SDL shows its first video frame.
// Later calls update the same child after a resize, rotation or dialog change.
func (c *Controller) Embed(v Viewport) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cmd == nil || c.stopping || c.closed {
		return false, nil
	}
	if !v.valid() {
		return false, errors.New("投屏区域尺寸无效")
	}
	ready, err := c.window.embed(v)
	if err != nil {
		c.log.add("内嵌投屏失败: " + err.Error())
		if restore := c.window.detach(false); restore != nil {
			c.log.add("恢复独立窗口失败: " + restore.Error())
		}
		return false, errors.New("当前环境无法内嵌投屏，已切换为独立窗口")
	}
	return ready, nil
}

// Detach restores the original window, optionally at the mouse drop position.
func (c *Controller) Detach(drop bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cmd == nil || c.stopping || c.closed {
		return nil
	}
	if err := c.window.detach(drop); err != nil {
		c.log.add("分离投屏失败: " + err.Error())
		return errors.New("无法分离投屏窗口，请重试")
	}
	return nil
}
