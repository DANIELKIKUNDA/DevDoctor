"""Start the Windows desktop binary with isolated, temporary Dart, PHP and C# parsers."""
import os
from pathlib import Path
import struct
import subprocess
import sys
import tempfile

base = Path(__file__).resolve().parent
if sys.version_info[:2] != (3, 13) or struct.calcsize("P") != 8:
    sys.exit("Python 3.13 x64 requis / required")
with tempfile.TemporaryDirectory(prefix="DevDoctor-Phase05-") as deps:
    subprocess.run([sys.executable, "-I", "-m", "pip", "--isolated", "install",
                    "--disable-pip-version-check", "--no-index", "--no-cache-dir",
                    "--no-deps", "--require-hashes", "--only-binary=:all:", "--target", deps,
                    "--find-links", base / "wheels", "-r", base / "multi-windows.lock"], check=True)
    subprocess.run([sys.executable, "-I", "-B", "-c",
                    "import sys; sys.path.insert(0,sys.argv[1]); import tree_sitter as t, tree_sitter_dart as d, tree_sitter_php, tree_sitter_c_sharp; "
                    "t.Parser(t.Language(d.language())).parse(b'class Receipt {}')", deps], check=True)
    env = {k:v for k,v in os.environ.items() if not k.upper().startswith("DEVDOCTOR_")}
    env.update(DEVDOCTOR_NS_PYTHON=sys.executable, DEVDOCTOR_NS_DEPS=deps,
               DEVDOCTOR_DART_PYTHON=sys.executable, DEVDOCTOR_DART_DEPS=deps,
               DEVDOCTOR_FLUTTER_ROOT=os.environ.get("FLUTTER_ROOT", ""),
               DEVDOCTOR_REMEMBER_LANGUAGE="1",
               DEVDOCTOR_TYPESCRIPT_MODULE=str(base.parent / "providers" / "typescript.js"))
    result = subprocess.run([base.parent / "devdoctor.exe", "studio-desktop"], cwd=base.parent, env=env)
    sys.exit(result.returncode)
