"""Read-only check for the two original ZIPs and companion SHA-256 manifest."""
from hashlib import sha256
from pathlib import Path, PurePosixPath
import plistlib
import stat
import struct
import sys
from zipfile import ZipFile

def require(ok, reason):
    if not ok:
        raise SystemExit("FAIL " + reason)

if len(sys.argv) != 2:
    sys.exit("Usage: python3 tools/verify_release.py DIRECTORY_CONTAINING_BOTH_ZIPS_AND_MANIFEST")

root = Path(sys.argv[1])
manifest = (root / "Akasha-1.4.2-Manifest.txt").read_text(encoding="utf-8")
mac = root / "Akasha-Mac-1.4.2.zip"
src = root / "Akasha-Source-1.4.2.zip"
for path in [mac, src]:
    digest = sha256(path.read_bytes()).hexdigest()
    require(f"{path.name}   {path.stat().st_size} bytes\nSHA-256   {digest}\n" in manifest, path.name)
    print("SHA-256", digest, path.name)

with ZipFile(mac) as app, ZipFile(src) as source:
    for z in (app, source):
        require(len(z.namelist()) == len(set(z.namelist())), "duplicate archive entry")
        entries = z.infolist()
        title = f"{Path(z.filename).name}   {len(entries)} entries / {sum(not f.is_dir() for f in entries)} files"
        require(manifest.count(title + "\n") == 1, "manifest section")
        section = manifest.split(title + "\n", 1)[1].split("\n\n", 1)[0].splitlines()
        require(len(section) == len(entries) + 1, "manifest row count")
        for f, row in zip(entries, section[1:]):
            name = PurePosixPath(f.filename)
            require(not name.is_absolute() and ".." not in name.parts and not stat.S_ISLNK(f.external_attr >> 16), f.filename)
            mode = stat.S_IMODE(f.external_attr >> 16)
            h = "-" * 64 if f.is_dir() else sha256(z.read(f)).hexdigest()
            require(row == f"{mode:04o} {f.file_size:14d}   {h}  {f.filename}", f.filename + " manifest")
        print("Manifest rows verified", len(entries))
        require(z.testzip() is None, "ZIP CRC")
    def files(z):
        return {f.filename for f in z.infolist() if not f.is_dir()}

    chosen = files(source)
    require(chosen == {p for p in files(app) if p.startswith("AkashaSource/") or p == "使用说明.txt"}, "source file set")
    for p in chosen:
        require(app.read(p) == source.read(p), p)
        require(app.getinfo(p).external_attr == source.getinfo(p).external_attr, p + " mode")
    print("Identical source files", len(chosen)-1, "plus instructions")
    bundle = "Akasha.app/Contents/"
    hashes = {}
    for line in app.read("App-SHA256.txt").decode("utf-8").splitlines():
        h, p = line.split("  ", 1)
        require(p not in hashes and sha256(app.read(p)).hexdigest() == h, p)
        hashes[p] = h
    require(set(hashes) == {p for p in files(app) if p.startswith("Akasha.app/")}, "app file set")
    notice = bundle + "Resources/Notices/"
    for item in hashes:
        if item.startswith(notice):
            require(app.read(item) == source.read("AkashaSource/"+item[len(notice):]), item)
    info = app.read(bundle+"Info.plist")
    require(info == source.read("AkashaSource/native/Info.plist"), "plist bytes")
    pl = plistlib.loads(info)
    require(pl["CFBundleShortVersionString"] == "1.4.2" and pl["CFBundleVersion"] == "17" and
            pl["CFBundleExecutable"] == "Akasha" and pl["CFBundlePackageType"] == "APPL", "app version")
    for item in ("MacOS/Akasha", "Helpers/AkashaService"):
        filename = bundle+item
        require(stat.S_IMODE(app.getinfo(filename).external_attr >> 16) == 0o755, filename)
        raw = app.read(filename)
        require(struct.unpack_from(">II", raw) == (0xcafebabe, 2), "fat header")
        archs = set()
        for i in range(2):
            cpu, sub, offset, size, align = struct.unpack_from(">IIIII", raw, 8+20*i)
            require(offset + size <= len(raw) and size > 32 and align <= 30 and offset % (1<<align)==0, "slice extent")
            magic, kind, _, exe = struct.unpack_from("<IIII", raw, offset)
            require(magic == 0xfeedfacf and kind == cpu and exe == 2, "Mach-O executable")
            archs.add(cpu)
        require(archs == {0x1000007, 0x100000c}, "architectures")
        print("MH_EXECUTE arm64 x86_64 0755",filename)
    print("PASS static comparison only. No Apple verification or app execution.")
