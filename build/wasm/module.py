"""Compile the optional in-memory tracker decoder with Zig 0.14.1."""
import base64
import hashlib
import io
import os
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
import urllib.request

VERSION = "4.7.4"
SHA256 = "d4b6108b6e8c7ecc106403bc4bab28fb46686867a7b5247567371ad557634c12"
ARCHIVE = f"libxmp-lite-{VERSION}"
URL = f"https://github.com/libxmp/libxmp/releases/download/libxmp-{VERSION}/{ARCHIVE}.tar.gz"
EXPORTS = (
    "malloc", "free", "xmp_create_context", "xmp_load_module_from_memory",
    "xmp_start_player", "duration_ms", "xmp_play_buffer", "xmp_restart_module",
    "xmp_seek_time_frame", "xmp_end_player", "xmp_release_module", "xmp_free_context",
)


def build(out, tmp):
    local = os.environ.get("LIBXMP_LITE_ARCHIVE")
    if local:
        data = Path(local).read_bytes()
    else:
        with urllib.request.urlopen(URL, timeout=60) as response:
            data = response.read()
    if hashlib.sha256(data).hexdigest() != SHA256:
        sys.exit("Unexpected libxmp-lite archive digest")
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as archive:
        for item in archive:
            name = Path(item.name)
            if item.isfile() and name.parts[0] == ARCHIVE and ".." not in name.parts:
                if name.suffix in (".h", ".c") or name.name == "README":
                    path = tmp / name
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_bytes(archive.extractfile(item).read())
    lib = tmp / ARCHIVE
    src = lib / "src"
    # The core player doesn't use the full library's MD5 code.
    files = sorted(p for p in src.glob("*.c") if p.name != "md5.c")
    files.extend(sorted((src / "loaders").glob("*.c")))
    binary = tmp / "xmp.wasm"
    subprocess.run([
        os.environ.get("ZIG", "zig"), "cc", "-target", "wasm32-wasi", "-mexec-model=reactor",
        "-Oz", "-fno-sanitize=undefined", "-DLIBXMP_CORE_PLAYER", "-DLIBXMP_STATIC",
        "-I", lib / "include/libxmp-lite", "-I", src, *files, Path(__file__).with_name("module.c"),
        *("-Wl,--export=" + symbol for symbol in EXPORTS), "-o", binary,
    ], check=True)
    # Keep the decoder and loader in the same cache entry, including after a rebuild without tracker support.
    loader = out / "main.js"
    marker = 'const trackerData = "";'
    js = loader.read_text(encoding="utf-8")
    if js.count(marker) != 1:
        sys.exit("Tracker placeholder missing")
    encoded = base64.b64encode(binary.read_bytes()).decode("ascii")
    loader.write_text(js.replace(marker, f'const trackerData = "{encoded}";'), encoding="utf-8")
    with (out / "LICENCE.txt").open("ab") as licenses:
        licenses.write(b"\n\n" + (lib / "README").read_bytes())


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as work:
        build(Path(sys.argv[1]), Path(work))
