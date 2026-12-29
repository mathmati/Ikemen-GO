"""Prepare the private host's browser files from a WebRTC build."""
import gzip
import hashlib
import json
from pathlib import Path
import sys

source = Path(__file__).resolve().parent


def prepare(game):
    qr = source / "node_modules/qrcode-generator/qrcode.js"
    if not qr.is_file():
        raise ValueError("Run npm ci --ignore-scripts in build/wasm/netplay first")
    (game / "invite-card.js").write_bytes(qr.read_bytes() + b"\n" + (source / "invite-card.js").read_bytes())
    icon = source.parents[2] / "external/icons/icon-src/Cylia/ikemen.svg"
    (game / "ikemen.svg").write_bytes(icon.read_bytes())
    licence = game / "LICENCE.txt"
    marker = b"QR Code Generator for JavaScript"
    if licence.exists() and marker not in licence.read_bytes():
        with licence.open("ab") as out:
            out.write(b"\n" + marker + b"\nCopyright (c) 2009 Kazuhiko Arase\nMIT License (above)\n")
    wasm = (game / "ikemen.wasm").read_bytes()
    if not wasm.startswith(b"\0asm\x01\0\0\0"):
        raise ValueError("Expected a WebAssembly module")
    info = {"size": len(wasm), "sha256": hashlib.sha256(wasm).hexdigest()}
    scripts = [source / "engine.js", source / "lobby.js", source.parent / "main.js"]
    js = '"use strict";\nwindow.__ikemenEngineFile = ' + json.dumps(info) + ";\n"
    js += "\n".join(path.read_text(encoding="utf-8") for path in scripts)
    (game / "main.js").write_bytes(js.encode("utf-8"))
    (game / "ikemen.wasm.gz").write_bytes(gzip.compress(wasm, compresslevel=6, mtime=0))
    for name in ("tournament.js", "watch.js", "chat.js", "room.js", "room.css", "enter.html", "enter.js", "bridge.js", "challenge.js", "find.html", "find.js", "find.css"):
        (game / name).write_bytes((source / name).read_bytes())


if __name__ == "__main__":
    prepare(Path(sys.argv[1]))
