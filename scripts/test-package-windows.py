#!/usr/bin/env python3
"""Offline regression checks for the portable Windows archive."""
import hashlib
import importlib.util
import pathlib
import posixpath
import re
import struct
import tempfile
import unittest
import zipfile

SPEC = importlib.util.spec_from_file_location("package_windows", pathlib.Path(__file__).with_name("package-windows.py"))
PKG = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(PKG)


class PackageTests(unittest.TestCase):
    def test_package_integrity_and_offline_links(self):
        # Minimal PE header fixture; actual releases are checked separately.
        raw = bytearray(128)
        raw[:2] = b"MZ"
        struct.pack_into("<I", raw, 60, 64)
        raw[64:68] = b"PE\0\0"
        struct.pack_into("<H", raw, 68, 0x8664)
        struct.pack_into("<H", raw, 88, 0x20B)
        with tempfile.TemporaryDirectory() as temp:
            folder = pathlib.Path(temp)
            binary = folder / "devdoctor.exe"
            binary.write_bytes(raw)
            archive = folder / "package.zip"
            digest = PKG.package(binary, archive)
            self.assertEqual(digest, hashlib.sha256(archive.read_bytes()).hexdigest())
            with zipfile.ZipFile(archive) as z:
                names = z.namelist()
                expected = {"devdoctor.exe", "SHA256SUMS.txt", "install-windows.ps1", "LISEZ-MOI.md", "Ouvrir DevDoctor Studio.cmd", "Mesurer DevDoctor.cmd", "benchmark-approved.py",
                            *("docs/" + name for name in PKG.GUIDES), *PKG.EXAMPLES}
                self.assertEqual(set(names), expected)
                self.assertEqual(len(names), len(expected))
                self.assertIsNone(z.testzip())
                self.assertEqual(z.read("devdoctor.exe"), raw)
                launcher = z.read("Ouvrir DevDoctor Studio.cmd")
                self.assertIn(b'"%~dp0devdoctor.exe" studio-desktop', launcher)
                self.assertIn(b"DisableDelayedExpansion", launcher)
                self.assertNotIn(b"%*", launcher)
                self.assertNotIn(b"powershell", launcher.lower())
                self.assertNotIn(b"bypass", launcher.lower())
                self.assertNotIn(b"exec", launcher.lower())
                benchmark_launcher = z.read("Mesurer DevDoctor.cmd")
                self.assertIn(b'python -I -S "%~dp0benchmark-approved.py" --interactive', benchmark_launcher)
                self.assertNotIn(b"bypass", benchmark_launcher.lower())
                self.assertNotIn(b"%*", benchmark_launcher)
                self.assertEqual(z.read("SHA256SUMS.txt").decode(), hashlib.sha256(raw).hexdigest() + "  devdoctor.exe\n")
                for name in names:
                    self.assertFalse(name.startswith("/") or ".." in pathlib.PurePosixPath(name).parts)
                    if name.endswith(".md"):
                        for link in re.findall(r"\]\(([^)]+)\)", z.read(name).decode("utf-8")):
                            if link.startswith(("https:", "http:", "#")):
                                continue
                            target = posixpath.normpath(posixpath.join(posixpath.dirname(name), link.split("#")[0]))
                            self.assertIn(target, expected, f"{name}: {link}")
            with self.assertRaises(FileExistsError):
                PKG.package(binary, archive)
            binary.write_bytes(b"not an executable")
            with self.assertRaises(ValueError):
                PKG.package(binary, folder / "invalid.zip")
            self.assertFalse((folder / "invalid.zip").exists())

    def test_unverified_provider_refused(self):
        with tempfile.TemporaryDirectory() as temp:
            folder = pathlib.Path(temp)
            (folder / "lib").mkdir()
            (folder / "lib/typescript.js").write_text("untrusted code")
            (folder / "LICENSE.txt").write_text("not a license")
            (folder / "ThirdPartyNoticeText.txt").write_text("not notices")
            with self.assertRaises(ValueError):
                PKG.provider_entries(folder)
            self.assertEqual(PKG.provider_entries(None), {})


if __name__ == "__main__":
    unittest.main()
