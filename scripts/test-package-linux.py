"""Check Linux archive contents, integrity and offline links."""
import hashlib
import importlib.util
from pathlib import Path
import posixpath
import re
import struct
import tarfile
import tempfile
import unittest

spec = importlib.util.spec_from_file_location("package_linux", Path(__file__).with_name("package-linux.py"))
pkg = importlib.util.module_from_spec(spec)
spec.loader.exec_module(pkg)


class LinuxTests(unittest.TestCase):
    def test_archive(self):
        raw = bytearray(64)
        raw[:6] = b"\x7fELF\x02\x01"
        struct.pack_into("<H", raw, 18, 62)
        with tempfile.TemporaryDirectory() as d:
            binary = Path(d) / "devdoctor"
            binary.write_bytes(raw)
            archive = Path(d) / "package.tar.gz"
            self.assertEqual(pkg.package(binary, archive), hashlib.sha256(archive.read_bytes()).hexdigest())
            with tarfile.open(archive, "r:gz") as tar:
                expected = {"devdoctor", "SHA256SUMS.txt", "LISEZ-MOI.md",
                            *("docs/" + n for n in pkg.common.GUIDES), *pkg.common.EXAMPLES}
                self.assertEqual(set(tar.getnames()), expected)
                self.assertEqual(len(tar.getnames()), len(expected))
                self.assertEqual(tar.getmember("devdoctor").mode, 0o755)
                self.assertEqual(tar.extractfile("devdoctor").read(), raw)
                self.assertEqual(tar.extractfile("SHA256SUMS.txt").read().decode(), hashlib.sha256(raw).hexdigest() + "  devdoctor\n")
                for entry in tar.getmembers():
                    self.assertTrue(entry.isfile())
                    self.assertNotIn("..", Path(entry.name).parts)
                    self.assertFalse(entry.name.startswith("/"))
                    if entry.name.endswith(".md"):
                        for link in re.findall(r"\]\(([^)]+)\)", tar.extractfile(entry).read().decode()):
                            if link.startswith(("https:", "http:", "#")):
                                continue
                            self.assertIn(posixpath.normpath(posixpath.join(posixpath.dirname(entry.name), link.split("#")[0])), expected)
            with self.assertRaises(FileExistsError):
                pkg.package(binary, archive)
            binary.write_bytes(b"invalid")
            with self.assertRaises(ValueError):
                pkg.package(binary, Path(d)/"invalid.tar.gz")


if __name__ == "__main__":
    unittest.main()
