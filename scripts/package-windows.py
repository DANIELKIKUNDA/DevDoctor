#!/usr/bin/env python3
"""Package a prebuilt Windows AMD64 DevDoctor candidate; no network required."""
import argparse
import hashlib
import pathlib
import struct
import zipfile

ROOT = pathlib.Path(__file__).resolve().parent.parent


def require_amd64_pe(data: bytes) -> None:
    if len(data) < 64 or data[:2] != b"MZ":
        raise ValueError("Not a Windows executable")
    offset = struct.unpack_from("<I", data, 60)[0]
    if offset + 26 > len(data) or data[offset:offset + 4] != b"PE\0\0":
        raise ValueError("Invalid PE header")
    machine = struct.unpack_from("<H", data, offset + 4)[0]
    magic = struct.unpack_from("<H", data, offset + 24)[0]
    if machine != 0x8664 or magic != 0x20B:
        raise ValueError("Expected Windows AMD64 PE32+")


def package(binary: pathlib.Path, output: pathlib.Path) -> str:
    data = binary.read_bytes()
    require_amd64_pe(data)
    checksum = hashlib.sha256(data).hexdigest()
    entries = {
        "devdoctor.exe": data,
        "SHA256SUMS.txt": f"{checksum}  devdoctor.exe\n".encode("ascii"),
        "install-windows.ps1": (ROOT / "scripts/install-windows.ps1").read_bytes(),
        "LISEZ-MOI.md": (ROOT / "docs/DEMARRAGE_WINDOWS.md").read_bytes(),
    }
    # Exclusive creation prevents accidentally replacing an earlier candidate.
    with output.open("xb") as stream, zipfile.ZipFile(stream, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=9) as archive:
        for name, content in entries.items():
            info = zipfile.ZipInfo(name, (2026, 1, 1, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o644 << 16
            archive.writestr(info, content, compresslevel=9)
    return hashlib.sha256(output.read_bytes()).hexdigest()


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=pathlib.Path)
    parser.add_argument("output", type=pathlib.Path)
    args = parser.parse_args()
    digest = package(args.binary, args.output)
    print(f"{digest}  {args.output.name}")


if __name__ == "__main__":
    main()
