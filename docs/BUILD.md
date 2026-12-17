# 构建和测试

## 两个平台一起打包

使用 macOS、支持 Core Audio Process Tap 的 Swift 工具链、Python 3.9+、Go 1.24+ 和 rsrc。构建脚本默认选择独立安装的 Command Line Tools。如使用完整 Xcode，请将 DEVELOPER_DIR 设为对应的 Developer 目录。

```sh
go install github.com/akavel/rsrc@v0.10.2
./build.sh
python3 package.py
(cd dist && shasum -a 256 -c SHA256SUMS.txt)
```

构建脚本会在 build 下生成图标和中间文件，在 dist 下生成 Mac 通用应用和 Windows x64 可执行文件。打包脚本包含使用说明、许可证和校验清单，打包后验证各项内容。Mac 仅做 ad-hoc 签名。没有配置开发者证书或上传公证。

## Windows 单独编译

在 64 位 Windows 的 PowerShell 中执行。图标是由根目录下的 Icon.swift 和 build.sh 生成的。

```powershell
Set-Location Windows
go install github.com/akavel/rsrc@v0.10.2
rsrc -arch amd64 -manifest app.manifest -ico AppIcon.ico -o icon_windows_amd64.syso
go test -v ./...
go vet ./...
go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o TongTing.exe .
```

如果系统找不到 rsrc，请将 Go 安装工具的 bin 目录加入 PATH。运行 `TongTing.exe --tray` 可检查托盘启动，无需写入登录项。

## Mac 离线检查

在项目根目录用 zsh 或 bash 运行。合成音频测试不读取其他应用的声音。界面导出使用虚构设备。

```sh
mkdir -p build
swiftc -O Mac/{Audio,Routes,AudioTests}.swift -o build/audio-test
build/audio-test
swiftc -D PREVIEW Mac/{Audio,App,Routes,RouteView,Preview}.swift -o build/preview
build/preview
build/preview --split
```

若已连接至少两个非虚拟输出，可运行以下探针，验证私有输出组的创建和清理。它不会切换默认输出或播放声音。

```sh
swiftc -O Mac/{Audio,Probe}.swift -o build/probe
build/probe
```

## 发布前的真机检查

- 用同一副耳机分别测试单独播放，随后使用双耳机和三设备组合。测试有线、USB、蓝牙混用，记录采样率和耳机型号。
- 两个独立应用分别播放不同内容，再互换目标设备。检查暂停重播、应用重启、拒绝授权、拔出耳机、蓝牙断开和睡眠唤醒。
- 检查关闭窗口后音频继续，托盘或菜单栏可以停止和退出。Windows 额外检查 Explorer 重启后的图标恢复以及还原系统默认偏好。
- 开启登录启动后注销并重新登录，确认不会自动录制或转播。关闭启动项后再次登录，确认不再驻留。
- 在目标机上分别记录空闲、双设备、长时间播放的内存和 CPU。比对一小时后缓冲延迟与内存趋势。虚拟机启动测试无法代替听感验收。
