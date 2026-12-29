"""Run on a desktop or virtual screen with native pickers stubbed."""
import json
import runpy
import sys
import tempfile
import tkinter as tk
from pathlib import Path
from unittest.mock import patch
from tkinter import filedialog, simpledialog

home = Path(__file__).resolve().parent
with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp)
    sample = root / "Payments.java"
    sample.write_text("import app.infra.Database;")
    for lang in ("fr", "en"):
        sys.argv = ["desktop.py", lang]
        output = root / (lang + ".json")
        with patch.object(filedialog, "askopenfilenames", return_value=(str(sample),)), \
             patch.object(simpledialog, "askstring", return_value="infra"), \
             patch.object(filedialog, "asksaveasfilename", return_value=str(output)), \
             patch.object(tk.Tk, "mainloop", lambda window: window.update()):
            app = runpy.run_path(str(home / "desktop.py"))
            assert "app.infra.Database" in app["view"].get("1.0", "end")
            assert ("explicites" if lang == "fr" else "Explicit") in app["root"].title()
            app["save"]()
            assert json.loads(output.read_text())["violations"] == 1
            app["root"].destroy()
            print(lang, "OK")
