"""Install only pinned local wheels in a temporary directory, then run the pilot."""
import subprocess
import sys
import tempfile
from pathlib import Path

home = Path(__file__).resolve().parent
with tempfile.TemporaryDirectory(prefix="DevDoctor-") as tmp:
    subprocess.run([sys.executable, "-I", "-m", "pip", "--isolated", "install",
                    "--no-index", "--no-cache-dir", "--no-deps", "--require-hashes",
                    "--only-binary=:all:", "--target", tmp, "--find-links", home / "wheels",
                    "-r", home / "windows.lock"], check=True)
    for script in ["test_imports.py", "desktop.py"]:
        subprocess.run([sys.executable, "-I", "-B", "-c",
                        "import runpy,sys; sys.path[:0]=sys.argv[1:3]; del sys.argv[1:3]; "
                        "runpy.run_path(sys.argv.pop(1),run_name='__main__')",
                        tmp, home, home / script, *([] if script.startswith("test") else sys.argv[1:])],
                       check=True)
