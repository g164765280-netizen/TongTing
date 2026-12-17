from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED
from hashlib import sha256

dist = Path(__file__).resolve().parent / "dist"
guide = dist/"使用说明.txt"
guide.write_bytes((dist.parent/"docs"/"guide.txt").read_bytes())
license_file=dist.parent/"LICENSE"
windows = dist/"TongTing-Windows-x64.zip"
mac = dist/"TongTing-Mac.zip"
with ZipFile(windows, 'w', ZIP_DEFLATED) as archive:
    archive.write(license_file,"LICENSE")
    for name in ("TongTing.exe","Go-LICENSE.txt"):
        archive.write(dist/name,name)
    archive.writestr(guide.name,guide.read_text().replace("\n","\r\n").encode("utf-8-sig"))
with ZipFile(mac, 'w', ZIP_DEFLATED) as archive:
    archive.write(license_file,"LICENSE")
    for path in (dist/"同听.app").rglob("*"):
        if path.is_file() and not path.name.startswith("."):
            archive.write(path,path.relative_to(dist))
    archive.write(guide,guide.name)
with (dist/"SHA256SUMS.txt").open("w") as sums:
    for path in (mac,windows):
        with ZipFile(path) as archive:
            assert archive.testzip() is None
            for name in archive.namelist():
                if name == "LICENSE":
                    assert archive.read(name)==license_file.read_bytes()
                elif name != guide.name:
                    assert archive.read(name)==(dist/name).read_bytes()
        print(sha256(path.read_bytes()).hexdigest(),path.name,sep="  ",file=sums)
