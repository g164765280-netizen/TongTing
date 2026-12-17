# 同听 · TongTing

[![Desktop checks](https://github.com/g164765280-netizen/TongTing/actions/workflows/check.yml/badge.svg)](https://github.com/g164765280-netizen/TongTing/actions/workflows/check.yml)
[![License MIT](https://img.shields.io/badge/license-MIT-007064)](LICENSE)

**两个人一起看电影，各戴一副耳机。** 想分开听时，也可以把音乐播放器送到耳机 A，把浏览器送到耳机 B。通过 Windows 系统托盘或 Mac 菜单栏控制，无需安装虚拟音频驱动。

[下载 Windows x64](https://github.com/g164765280-netizen/TongTing/releases/download/v1.2.0-beta.1/TongTing-Windows-x64.zip) · [下载 macOS 通用版](https://github.com/g164765280-netizen/TongTing/releases/download/v1.2.0-beta.1/TongTing-Mac.zip) · [校验值与版本说明](https://github.com/g164765280-netizen/TongTing/releases/tag/v1.2.0-beta.1) · [详细使用说明](docs/guide.txt)

> **1.2 Beta 1** 用于公开测试。Windows 文件没有发行商签名。Mac 使用本地临时签名，未经 Apple 公证。系统可能拦截下载的应用。可核对 SHA-256 或按[构建说明](docs/BUILD.md)自行编译，无需关闭系统安全功能。

<p align="center">
  <img src="docs/listen.png" width="45%" alt="同听模式，勾选两副耳机">
  <img src="docs/split.png" width="45%" alt="应用分流，为音乐和浏览器分配不同耳机">
</p>

上图为 Mac 界面示例，使用模拟设备名和应用名。

## 开始使用

先把每副耳机连到电脑，分别确认可以播放，再调低音量。系统需要把它们识别为可同时使用的独立输出。普通一分二耳机线通常只能让两人听到同一段内容。

| 功能 | Windows 10 / 11 x64 | macOS 13+，Apple 芯片与 Intel |
| --- | --- | --- |
| 多人同听 | 将第一副耳机设为系统默认，勾选其他耳机后点“开始同听” | 选择至少两台输出，取消不想外放的扬声器，点“开始同听” |
| 应用分流 | 让应用先播放，点“应用分流 → 刷新”，逐个选择耳机。设置由 Windows 保存 | 需要 macOS 14.2+。刷新后分配耳机，点“开始分流”。停止后回到原输出 |
| 声道 | 同听的附加设备可调，要求默认输出使用双声道 32 位浮点混音格式 | 分流可逐个应用调节声道与音量 |
| 退出 | 右键托盘图标 → 退出同听 | 点击菜单栏耳机或波形图标 → 退出同听 |

五种声道模式包括立体声、单声道、左右互换、只取左声道、只取右声道。最后两种会把选中的声道送到两侧。窗口显示的是系统声道数和采样率。蓝牙编码、协议和并发连接能力由设备及系统决定，同听不强制切换编码，也不保证多副蓝牙耳机完全同步。

## 托盘、菜单栏与登录自启

- **Windows** 解压到固定文件夹，再启动 TongTing.exe。左键点击托盘图标打开窗口，右键可开启“登录时启动”、进入分流或打开系统声音设置。如果图标在隐藏区，可将它拖到音量图标旁。同听有独立的[通知区域图标](https://learn.microsoft.com/windows/win32/shell/notification-area)，不会替换 Wi-Fi 和音量的快速设置面板。
- **Mac** 把同听.app 放进“应用程序”。点击顶部耳机图标，勾选“登录时启动”。若系统要求批准，请通过菜单进入登录项设置。开启后首次启动仅显示菜单栏图标。
- **默认不自启**。开启后，当前用户登录时只启动后台控制入口。不会自动开始录制或转播。关闭窗口仍可继续听，使用菜单中的停止或退出命令结束。
- **移动或卸载** 前先关闭登录启动。Windows 应用分流若要撤销，请在各应用播放时选择“跟随系统默认”，再退出并删除程序。Mac 若异常退出后仍残留临时输出组，可重开面板尝试清理，或在“音频 MIDI 设置”中移除“同听 · 多设备输出”。

## 权限与隐私

| 场景 | 系统行为 |
| --- | --- |
| Windows | 以当前用户运行，不要求管理员权限。选择自启时写入[当前用户 Run 项](https://learn.microsoft.com/windows/win32/setupapi/run-and-runonce-registry-keys)，取消时移除同听这一项 |
| Mac 登录项 | 用 [SMAppService](https://developer.apple.com/documentation/servicemanagement/smappservice) 注册和取消，是否批准由用户决定 |
| Mac 应用分流 | 首次启动转播时可能要求允许录制系统音频。若拒绝，可在“隐私与安全性”中检查系统音频录制权限。多人同听无需此权限 |

桌面程序不上传音频、不录音存盘、不读取麦克风。Mac 本地保存上次选择与恢复输出所需的设备标识。多人同听可能包含通知和通话声音，拔耳机或切换输出前请先暂停，避免回退到扬声器。

## 版本记录

| 版本 | 内容 |
| --- | --- |
| **1.2 Beta 1** | 原生 Windows 托盘和 Mac 菜单栏，登录自启开关、后台停止与退出、空闲时停止轮询、跨平台自动测试 |
| [1.1 Beta 1](https://github.com/g164765280-netizen/TongTing/tree/v1.1.0-beta.1) | 增加应用分流、五种声道映射、音量调节和音频格式显示。此版本为仓库首个源码快照 |
| 1.0 原型 | Windows 混音转播与 Mac 多输出设备，支持选择多台设备和停止恢复。仅保留版本说明 |

## 实现与资源占用

Windows 用 [WASAPI 回环](https://learn.microsoft.com/windows/win32/coreaudio/loopback-recording) 读取默认输出的共享混音，每个附加设备使用独立的有界缓冲。应用分流使用非公开的 Windows 音频策略接口，布局参考 [EarTrumpet](https://github.com/File-New-Project/EarTrumpet/tree/master/EarTrumpet/Interop/MMDeviceAPI)。若某个系统版本不兼容，可从应用内打开[系统混音器](https://support.microsoft.com/en-us/windows/hardware/audio/fix-app-audio-not-working-while-system-sounds-work-in-windows)设置输出。

Mac 通过 Core Audio 组合多台设备。分流时通过[进程音频 Tap](https://developer.apple.com/documentation/coreaudio/capturing-system-audio-with-core-audio-taps)获取所选进程的输出，转播期间抑制原声。每条通道分别缓冲和重采样。停止后释放通道。空闲时不定时扫描设备，插拔后可点击刷新。

[GitHub Actions 后台启动抽测](https://github.com/g164765280-netizen/TongTing/actions/runs/49950915319)在启动约 3 秒后开始，观察 8 秒。两个平台的内存统计口径不同，数据仅代表当次虚拟机空闲状态。

| 测试环境 | 采样结束时内存 | 8 秒内累计 CPU 时间增量 |
| --- | --- | --- |
| Windows x64，托盘启动参数 | 工作集约 12.6 MiB | 计数器未测到增加 |
| macOS 15 ARM64，仅菜单栏 | RSS 约 26.0 MiB | 约 0.04 秒 |

自动检查覆盖编译、后台启动、Windows 单实例、缓冲和声道处理、Mac 双路离线重采样。**未完成**实体双耳机试听、长时间蓝牙稳定性、Intel Mac 实机、登录自启与交互式权限验收。受保护内容、独占播放和浏览器共享音频进程可能限制分流，不能保证按网页标签拆分。

[构建与测试清单](docs/BUILD.md) · [反馈问题](https://github.com/g164765280-netizen/TongTing/issues) · [MIT 许可证](LICENSE)
