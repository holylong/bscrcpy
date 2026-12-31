# Bscrcpy 安卓投屏

非官方中文桌面启动器。界面使用 Go、Wails 和系统 WebView，画面仍由原生 scrcpy 窗口显示，不需要在手机上手动安装应用。安装包包含各自平台的 scrcpy 5.2、scrcpy-server 和 ADB，不替换系统命令；网页文件单独打开时只能预览，不能控制设备。

## 安装与卸载

从 [Bscrcpy v5.2.1 发布页](https://github.com/holylong/bscrcpy/releases/tag/v5.2.1) 下载安装包和同名 `.sha256` 文件，或按下方流程自行构建。请只安装可信来源的构建。

- **Ubuntu 24.04 / Debian 12 及以上，x86-64**：在安装包所在目录运行 `sudo apt install ./bscrcpy_5.2.1_amd64.deb`。也可在支持软件包安装的桌面中双击 `.deb`。APT 会处理 GTK 3、WebKitGTK 4.1 等依赖。安装后从应用菜单打开 **Bscrcpy 安卓投屏**，或运行 `bscrcpy`。卸载用 `sudo apt remove bscrcpy`。
- **Windows 10 / 11，x64**：运行 `Bscrcpy-5.2.1-win64-Setup.exe`。向导安装到当前用户的 `%LOCALAPPDATA%\Programs\Bscrcpy`，创建开始菜单入口，可选桌面快捷方式。缺少 WebView2 时，首次启动会询问是否联网安装微软运行时。安装包未签名，请核对来源和校验值。通过系统「已安装的应用」或安装目录的 `Uninstall.exe` 卸载。

升级或卸载前先结束投屏并关闭 Bscrcpy。ADB 是共享服务，程序不会强制结束其他调试会话。若 Windows 提示 `adb.exe` 被占用，请先退出使用该 ADB 的调试工具并在其空闲后重试。卸载不会清除系统运行时、ADB 授权密钥或 WebView 用户偏好。

## 连接手机

1. **USB**：解锁手机，在开发者选项中启用 USB 调试，使用可传输数据的 USB 线，确认手机上的授权。设备每 3 秒自动刷新，也可以手动刷新。Linux 出现「无权限」时检查 udev 规则和 `plugdev` 组；Windows 确认安装了手机厂商的 ADB 驱动。
2. **无线**：使用同一可信局域网。Android 11+ 首次连接可在手机的「无线调试」中选择「使用配对码配对设备」，在 Bscrcpy 的「无线连接 → 配对设备」中填写弹窗里的 `IPv4:配对端口` 和六位配对码。成功后切回手机无线调试主页，使用主页的 `IPv4:连接端口` 进行连接。已启用传统 ADB TCP/IP 的设备直接输入地址与端口即可，例如 `192.168.1.100:5555`。不用时建议关闭手机的无线调试。
3. **投屏**：多台设备时从顶部下拉框选择设备。设置分辨率上限（长边）、帧率、码率和编码，点击「开始投屏」。音频需要 Android 11+，手机息屏需要键鼠控制。投屏时设置锁定，点击「停止投屏」或在投屏窗口按左 Alt + Q 后可重新调整。关闭面板会停止它创建的投屏进程。

## 内嵌与独立窗口

- **内嵌**（默认）：画面随主窗口缩放，保持手机比例。按住顶部「拖出为独立窗口」把手拖到桌面后松开，或点击底部「独立窗口」。在画面上滑动仍然是操作手机。
- **独立窗口**：可移动、缩放、置顶。点击主界面底部「收回主窗口」重新嵌入，不会重启 scrcpy 或重新连接手机。全屏请在独立窗口使用，收回前先退出全屏。
- 在「投屏选项」中选择下次启动方式。投屏中的临时分离、收回不会更改此偏好。
- Windows 使用原生子窗口。Linux 需要 X11 或 XWayland；纯 Wayland、显式选择 Wayland 后端或窗口管理器不允许嵌入时，仍可使用独立窗口。

偏好设置保存在当前用户的 WebView 本地存储，支持切换深色模式和恢复默认投屏参数。日志仅保留本次运行的最近 32 KiB，分享前请隐藏设备序列号和地址。配对码不会保存到偏好设置或运行日志。更多排查步骤见[常见问题](../FAQ.md)。

## 从源码打包

在 Linux x86-64 上构建，两端共用一份界面，无需 Node.js、Windows 虚拟机或 Wails CLI。使用 Go 1.26 或更高版本、Python 3.12+，以及以下工具（Ubuntu 24.04 示例）：

```sh
sudo apt install build-essential curl pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev dpkg-dev nsis python3-pil
python3 desktop/package.py          # 两个平台；也可指定 linux 或 windows
(cd dist && sha256sum -c *.sha256)
```

Linux 目标需要 GTK/WebKit 开发包。Windows 目标需要 NSIS 3.09+（含 amd64-unicode stub）、Pillow 和构建脚本指定版本的 go-winres。依赖通过 Go 模块下载。默认使用 Genymobile 官方 v5.2 的便携发行包，缓存在 `build-desktop/cache/`，解压前按[Linux](../doc/linux.md)和[Windows](../doc/windows.md)文档核验 SHA-256。若修改了 C 客户端或 Android 服务端，请按仓库原有 [release 脚本](../release/)准备 `release/work/build-server/server/scrcpy-server`、`build-linux-x86_64/dist/` 或 `build-win64/dist/`，然后执行 `python3 desktop/package.py linux --local-engine` 或 `python3 desktop/package.py windows --local-engine`。此选项只适用于自己构建的可信产物。

```sh
cd desktop
go test -race -tags desktop,production,webkit2_41 ./...
```

测试使用临时模拟进程，不访问手机。桌面端集成调试时，确保可执行程序旁的 `engine/` 包含匹配的同平台运行文件。无需安装即可用 `dpkg-deb -x dist/bscrcpy_5.2.1_amd64.deb build-desktop/preview` 解包，并启动 `build-desktop/preview/opt/bscrcpy/bscrcpy`。
