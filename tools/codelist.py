#!/usr/bin/env python3
"""The code update lists for a release (DESIGN.md 16.38; app/main/codeupdate.js).

  tools/codelist.py OUT VERSION BASE SERVER_URL HAVE_FILE [PREVIOUS_WINDOWS_LIST]

For each platform it writes OUT/code-<os>-amd64.json: Eris's code (app.asar),
the helper's files and the server, each with its sha256 and address. The code
and the helper are stored by content in the "eris-files" release, compressed:
a file whose content is already there (listed in HAVE_FILE, one name a line)
keeps its address and isn't uploaded again. The ones that are new are written
to OUT/blobs/ for tools/release.sh to upload. The server is the release's own
compressed eris-server-<os>-amd64.gz asset (servers download it from there
anyway), at SERVER_URL/<name>.gz. With a previous list, the Windows helper's
entries are taken from it as they are: its source hasn't changed since.
"""
import gzip
import hashlib
import json
import os
import sys

R = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
FILES = "https://github.com/freethought78/Eris/releases/download/eris-files/"
HELPER = {
    "linux": ("helper/bin", ["ptsend", "ptrecv", "eris-keys"]),
    "windows": ("helper/dist/windows", ["ptsend.exe", "ptrecv.exe", "eris-keys.exe", "SDL2.dll",
                                        "ViGEmBus-setup.exe", "VIGEMBUS-LICENSE.txt"]),
}


def main():
    out, version, base, server_url, have_file = sys.argv[1:6]
    kept = {}
    if len(sys.argv) > 6:
        kept = {f["path"]: f for f in json.load(open(sys.argv[6]))["files"] if f["path"].startswith("helper/")}
    have = set(open(have_file).read().split()) if os.path.exists(have_file) else set()
    blobs = os.path.join(out, "blobs")
    os.makedirs(blobs, exist_ok=True)

    def entry(path_in_code, src, mode=None, url=None):
        data = open(src, "rb").read()
        sha = hashlib.sha256(data).hexdigest()
        if url is None:
            name = f"{sha[:24]}-{os.path.basename(src)}.gz"
            if name not in have and not os.path.exists(os.path.join(blobs, name)):
                with open(os.path.join(blobs, name), "wb") as f:
                    f.write(gzip.compress(data, 9, mtime=0))
            url = FILES + name
        e = {"path": path_in_code, "sha256": sha, "size": len(data), "url": url}
        if mode:
            e["mode"] = mode
        return e

    asar = os.path.join(out, "app.asar")
    for os_name, (hdir, names) in HELPER.items():
        files = [entry("app.asar", asar)]
        for n in names:
            if os_name == "windows" and f"helper/{n}" in kept:
                files.append(kept[f"helper/{n}"])
                continue
            files.append(entry(f"helper/{n}", os.path.join(R, hdir, n), 0o755 if os_name == "linux" else None))
        exe = "eris-server.exe" if os_name == "windows" else "eris-server"
        asset = f"eris-server-{os_name}-amd64" + (".exe" if os_name == "windows" else "")
        files.append(entry(f"server/{exe}", os.path.join(out, asset), 0o755 if os_name == "linux" else None,
                           f"{server_url}/{asset}.gz"))
        with open(os.path.join(out, f"code-{os_name}-amd64.json"), "w") as f:
            json.dump({"version": version, "base": base, "files": files}, f, indent=1)
    new = sorted(os.listdir(blobs))
    size = sum(os.path.getsize(os.path.join(blobs, n)) for n in new)
    print(f"   code lists written; {len(new)} new file(s) to upload, {size / 1e6:.1f} MB")


main()
