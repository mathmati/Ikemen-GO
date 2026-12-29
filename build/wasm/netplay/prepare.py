"""Prepare the private host's browser files from a WebRTC build."""
import gzip
import hashlib
import json
from pathlib import Path
import sys

source = Path(__file__).resolve().parent


def prepare(game):
    wasm = (game / "ikemen.wasm").read_bytes()
    if not wasm.startswith(b"\0asm\x01\0\0\0"):
        raise ValueError("Expected a WebAssembly module")
    info = {"size": len(wasm), "sha256": hashlib.sha256(wasm).hexdigest()}
    scripts = [source / "engine.js", source / "lobby.js", source.parent / "main.js"]
    js = '"use strict";\nwindow.__ikemenEngineFile = ' + json.dumps(info) + ";\n"
    js += "\n".join(path.read_text(encoding="utf-8") for path in scripts)
    (game / "main.js").write_bytes(js.encode("utf-8"))
    (game / "ikemen.wasm.gz").write_bytes(gzip.compress(wasm, compresslevel=6, mtime=0))
    for name in ("room.js", "room.css", "enter.html", "enter.js", "bridge.js", "challenge.js", "find.html", "find.js", "find.css"):
        (game / name).write_bytes((source / name).read_bytes())


if __name__ == "__main__":
    prepare(Path(sys.argv[1]))
