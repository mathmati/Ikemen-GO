"""Package runtime files without bundling the screenpack's editable sources."""
import sys
from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED


def collect(files, root, dirs):
    for directory in dirs:
        for path in (root / directory).rglob("*"):
            name = path.relative_to(root)
            if any(part.startswith(".") for part in name.parts):
                continue
            if path.is_file() and not path.is_symlink():
                files[name.as_posix()] = path


def main(output, content, screenpack):
    files = {}
    if content:
        root = Path(content).resolve()
        if root in Path(output).resolve().parents:
            sys.exit("The game directory must not contain the Web build output.")
        collect(files, root, ["."])
        if not files:
            sys.exit("The game directory has no files to package.")
    else:
        collect(files, Path("."), ["data", "external", "font"])
        if screenpack:
            collect(files, Path(screenpack), ["chars", "data", "font", "sound", "stages", "video"])
        files["data/system.base.def"] = Path("src/resources/defaultMotif.ini")

    # The browser loader reads the classic ZIP central directory.
    with ZipFile(output, "w", compression=ZIP_DEFLATED, allowZip64=False) as archive:
        for name in sorted(files):
            archive.write(files[name], name)


if __name__ == "__main__":
    main(*sys.argv[1:])
