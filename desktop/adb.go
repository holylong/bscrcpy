package main

import (
	"context"
	"errors"
	"net/netip"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Device struct {
	Serial string `json:"serial"`
	Model  string `json:"model"`
	State  string `json:"state"`
}

// A serial may contain spaces. Match the last known state, as in adb_parser.c.
var deviceLine = regexp.MustCompile(`^(.+)\s+(device|unauthorized|offline|authorizing|connecting|no permissions|bootloader|host|recovery|rescue|sideload|detached)(?:[;\s]|$)(.*)$`)

func parseDevices(output string) []Device {
	devices := []Device{}
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "*") || strings.HasPrefix(line, "adb server") {
			continue
		}
		match := deviceLine.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		d := Device{Serial: strings.TrimSpace(match[1]), State: match[2]}
		for _, field := range strings.Fields(match[3]) {
			if model, found := strings.CutPrefix(field, "model:"); found {
				d.Model = strings.ReplaceAll(model, "_", " ")
			}
		}
		devices = append(devices, d)
	}
	return devices
}

func (c *Controller) adb(input string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(c.dir, "adb"+suffix), args...)
	cmd.Dir = c.dir
	cmd.Stdin = strings.NewReader(input)
	cmd.WaitDelay = time.Second
	configure(cmd)
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return "", errors.New("ADB 响应超时，请检查设备和网络后重试")
	}
	if err != nil {
		// Never log a pairing code, even if adb echoes the input.
		if input == "" {
			c.log.add("ADB: " + err.Error() + "\n" + string(out))
		}
		return "", errors.New("ADB 执行失败，请检查设备连接或查看运行日志")
	}
	return string(out), nil
}

func (c *Controller) Devices() ([]Device, error) {
	out, err := c.adb("", "devices", "-l")
	if err != nil {
		return nil, err
	}
	return parseDevices(out), nil
}

func validAddress(address string) bool {
	addr, err := netip.ParseAddrPort(address)
	return err == nil && addr.Addr().Is4() && !addr.Addr().IsUnspecified() && addr.Port() != 0
}

func (c *Controller) Connect(address string) error {
	if !validAddress(address) {
		return errors.New("请输入正确的 IPv4 地址和端口，例如 192.168.1.2:5555")
	}
	out, err := c.adb("", "connect", address)
	if err != nil {
		return err
	}
	c.log.add(out)
	// adb can return exit code zero even on failure.
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "connected to "+address || line == "already connected to "+address {
			return nil
		}
	}
	return errors.New("连接失败，请确认在同一局域网内，且使用的是连接端口而非配对端口")
}

var pairingCode = regexp.MustCompile(`^[0-9]{6}$`)

func (c *Controller) Pair(address, code string) error {
	if !validAddress(address) || !pairingCode.MatchString(code) {
		return errors.New("请输入配对页面的 IPv4 地址、端口和六位配对码")
	}
	out, err := c.adb(code+"\n", "pair", address)
	if err != nil || !strings.Contains(out, "Successfully paired to ") {
		return errors.New("配对失败，请确认手机的配对窗口仍打开，并使用最新的配对端口和配对码")
	}
	c.log.add("无线配对成功")
	return nil
}
