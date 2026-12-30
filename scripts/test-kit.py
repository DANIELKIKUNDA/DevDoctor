"""Check a prepared DevDoctor folder in every language: clean, mistake, fix.

Usage: python scripts/test-kit.py KIT   (Java needs a JDK 21, scripts need Node.js)
"""
import json, os, shutil, subprocess, sys, tempfile, time
from pathlib import Path

kit = Path(sys.argv[1]).resolve()
tool = kit / ("devdoctor.exe" if os.name == "nt" else "devdoctor")
examples = Path(__file__).resolve().parents[1] / "qualification/final/examples"
failures = 0
with tempfile.TemporaryDirectory() as tmp:
    tmp = Path(tmp).resolve()
    (tmp / "config").mkdir()
    # Nothing is preset: the program must find its analyzers by itself.
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith("DEVDOCTOR_")}
    env.update(XDG_CONFIG_HOME=str(tmp / "config"), APPDATA=str(tmp / "config"), DEVDOCTOR_LANG="en")

    def guard(root, *args):
        r = subprocess.run([str(tool), "--project", str(root), "--format", "agent-json", "guard", *args],
                           env=env, capture_output=True, timeout=180)
        return r.returncode, json.loads(r.stdout)

    def copy(example, root):
        shutil.copytree(examples / example, root, dirs_exist_ok=True)

    for language in ("Java", "CSharp", "PHP", "Dart", "Vue", "Svelte"):
        root = tmp / language
        copy(language + "-Correction", root)
        start = time.perf_counter()
        steps = [guard(root, "setup")]
        copy(language + "-Erreur", root)
        steps.append(guard(root))
        copy(language + "-Correction", root)
        steps.append(guard(root))
        codes = [code for code, _ in steps]
        ok = codes == [0, 10, 0] and steps[0][1]["files"] > 0
        failures += not ok
        print("OK  " if ok else "FAIL", language, codes, round(time.perf_counter() - start, 1), "s")
        if not ok:
            for _, reply in steps:
                print("    ", json.dumps(reply, ensure_ascii=False)[:600])
sys.exit(1 if failures else 0)
