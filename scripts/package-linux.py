#!/usr/bin/env python3
"""Package a prebuilt Linux AMD64 DevDoctor candidate; no network required."""
import argparse
import gzip
import hashlib
import importlib.util
import io
from pathlib import Path
import struct
import tarfile

spec = importlib.util.spec_from_file_location("package_windows", Path(__file__).with_name("package-windows.py"))
common = importlib.util.module_from_spec(spec)
spec.loader.exec_module(common)


def package(binary, output, typescript_package=None):
    data = binary.read_bytes()
    if len(data) < 64 or data[:6] != b"\x7fELF\x02\x01" or struct.unpack_from("<H", data, 18)[0] != 62:
        raise ValueError("Expected Linux AMD64 ELF64 little endian")
    checksum = hashlib.sha256(data).hexdigest()
    guide = (common.ROOT / "docs/DEMARRAGE_LINUX.md").read_text(encoding="utf-8")
    for filename in common.GUIDES:
        guide = guide.replace(f"]({filename}", f"](docs/{filename}")
    entries = {"devdoctor": data, "SHA256SUMS.txt": f"{checksum}  devdoctor\n".encode("ascii"),
               "LISEZ-MOI.md": guide.encode("utf-8")}
    for filename in [*(f"docs/{name}" for name in common.GUIDES), *common.EXAMPLES]:
        entries[filename] = (common.ROOT / filename).read_bytes()
    entries.update(common.provider_entries(typescript_package))
    with output.open("xb") as stream, gzip.GzipFile(fileobj=stream, mode="wb", filename="", mtime=0) as compressed, tarfile.open(fileobj=compressed, mode="w") as archive:
        for name, content in entries.items():
            info = tarfile.TarInfo(name)
            info.size = len(content)
            info.mode = 0o755 if name == "devdoctor" else 0o644
            archive.addfile(info, io.BytesIO(content))
    return hashlib.sha256(output.read_bytes()).hexdigest()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--typescript-package", type=Path, help="Extracted verified npm typescript@5.8.3 package")
    args = parser.parse_args()
    print(f"{package(args.binary, args.output, args.typescript_package)}  {args.output.name}")
