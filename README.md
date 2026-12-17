# 同听

Windows x64 和 macOS 13+ 的本地多设备播放工具。使用步骤见 [使用说明](docs/guide.txt)。

- Mac 使用 Core Audio 的临时多输出设备。系统默认输出优先作为时钟源，其余设备启用漂移补偿。应用保留上次勾选的设备 UID 和原默认输出 UID，供恢复使用。
- Windows 使用 WASAPI 共享模式回环和每台目标设备独立的缓冲。系统音频引擎处理格式转换。程序不安装驱动，保持系统默认输出不变。队列通过少量增减帧来限制长期漂移，无法消除硬件延迟。
- 界面预览使用模拟设备名。音频路由只在用户点击开始后启用。

## 构建

在 Mac 上使用 Command Line Tools、Go 1.27.4、Python 3 和 rsrc。构建脚本默认使用 /Library/Developer/CommandLineTools。

```sh
go install github.com/akavel/rsrc@v0.10.2
./build.sh
```

## 检查

```sh
export DEVELOPER_DIR=/Library/Developer/CommandLineTools
mkdir -p build
swiftc -O Mac/Audio.swift Mac/Probe.swift -o build/probe && build/probe
swiftc -D PREVIEW Mac/{Audio,App,Routes,RouteView,Preview}.swift -o build/preview && build/preview
(cd Windows && go test ./... && GOOS=windows GOARCH=amd64 go vet ./...)
```

探针需要两台非虚拟输出。它创建私有输出组，检查成员和声道数并删除，不切换默认输出。手动验收时请分别检查两台和三台设备、播放暂停、热插拔、切换默认输出、退出恢复及不同采样率。

参考资料包括 [Apple 多输出设备](https://support.apple.com/guide/audio-midi-setup/play-audio-through-multiple-devices-at-once-ams7c093f372/mac)、[Microsoft WASAPI 回环](https://learn.microsoft.com/en-us/windows/win32/coreaudio/loopback-recording)和[音频流标志](https://learn.microsoft.com/en-us/windows/win32/coreaudio/audclnt-streamflags-xxx-constants)。

## 1.1 应用分流

- Mac 分流使用进程级私有 Core Audio tap，只在读取期间抑制所选进程原输出。每一路经过独立的有界环形缓冲和 AVAudioEngine 输出到指定设备。首次使用时需同意系统音频录制。以 Apple 的 [Core Audio taps 说明](https://developer.apple.com/documentation/coreaudio/capturing-system-audio-with-core-audio-taps)为准。
- Windows 遍历活动播放会话，通过 Windows.Media.Internal.AudioPolicyConfig 设置该进程对应应用的持久播放偏好。接口布局参照 [EarTrumpet 的 WinRT 接口定义](https://github.com/File-New-Project/EarTrumpet/tree/master/EarTrumpet/Interop/MMDeviceAPI)。这不是公开稳定的 API。保留系统混音器入口。分流不改动输入或通信角色。
- Mac 分流和 Windows 多人同听附加设备可选 5 种声道映射。Windows 分流与 Mac 多人同听交给系统渲染。支持范围和恢复步骤见使用说明。

```sh
swiftc -O Mac/{Audio,Routes,AudioTests}.swift -o build/audio-test && build/audio-test
build/preview --split
python3 package.py
```
