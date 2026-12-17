#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
export DEVELOPER_DIR="${DEVELOPER_DIR:-/Library/Developer/CommandLineTools}"
app="dist/同听.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" build/AppIcon.iconset
cp docs/guide.txt "$PWD/dist/使用说明.txt"
swift Icon.swift
iconutil -c icns build/AppIcon.iconset -o "$app/Contents/Resources/AppIcon.icns"
cp Mac/Info.plist "$app/Contents/"
for arch in arm64 x86_64; do
  swiftc -target "$arch-apple-macosx13.0" -Osize -whole-module-optimization -file-prefix-map "$PWD"=. Mac/Audio.swift Mac/App.swift Mac/Routes.swift Mac/RouteView.swift -o "build/mac-$arch"
done
lipo -create build/mac-arm64 build/mac-x86_64 -output "$app/Contents/MacOS/TongTing"
strip -x "$app/Contents/MacOS/TongTing"
codesign --force --sign - "$app"
codesign --verify --deep --strict --all-architectures "$app"
# ICO can contain PNG images directly.
python3 - <<'PY'
import struct, pathlib
sizes = [16,32,64,128,256]
parts = [pathlib.Path('build/AppIcon.iconset/icon_'+f+'.png').read_bytes() for f in ['16x16','32x32','32x32@2x','128x128','256x256']]
header = struct.pack('<HHH',0,1,len(parts))
offset = 6+16*len(parts)
for size,part in zip(sizes,parts):
    header += struct.pack('<BBBBHHII',size%256,size%256,0,0,1,32,len(part),offset)
    offset += len(part)
pathlib.Path('build/AppIcon.ico').write_bytes(header+b''.join(parts))
PY
cd Windows
"$(go env GOPATH)/bin/rsrc" -arch amd64 -manifest app.manifest -ico ../build/AppIcon.ico -o icon_windows_amd64.syso
go test ./...
export GOARCH=amd64 GOOS=windows CGO_ENABLED=0
go vet ./...
go build -buildvcs=false -trimpath -ldflags="-H=windowsgui -s -w" -o ../dist/TongTing.exe .
cp -f "$(go env GOPATH)/pkg/mod/golang.org/x/sys@v0.38.0/LICENSE" ../dist/Go-LICENSE.txt
