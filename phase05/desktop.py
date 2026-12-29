"""Optional file picker for the separate Windows pilot."""
import json
from pathlib import Path
import re
import sys
import tkinter as tk
from tkinter import filedialog, messagebox, simpledialog
from tkinter.scrolledtext import ScrolledText

from imports import audit

fr = "en" not in sys.argv
def tr(a, b):
    return a if fr else b

root = tk.Tk()
root.withdraw()
title = "DevDoctor  •  " + tr("Imports explicites", "Explicit imports")
paths = filedialog.askopenfilenames(title=title, filetypes=[("Java, Dart, PHP, C#", "*.java *.dart *.php *.cs")])
if not paths:
    sys.exit()
segment = simpledialog.askstring(title, tr("Segment interdit (ex. infra)", "Forbidden segment (e.g. infra)"),
                                 initialvalue="infra")
if segment is None:
    sys.exit()
if not re.fullmatch(r"[\w-]+", segment):
    messagebox.showerror(title, tr("Entrez un seul segment.", "Enter one segment."))
    sys.exit(2)
report = audit(list(map(Path, paths)), segment)
root.title(title)
root.geometry("820x500")
root.deiconify()
banner = tr("Imports interdits", "Forbidden imports") + f"   {report['violations']}    |    " + tr(
    "Fichiers", "Files") + f"   {len(paths)}"
if report["incomplete"]:
    banner += tr("    |    Incomplet", "    |    Incomplete")
tk.Label(root, text=banner, bg="#153147", fg="white", font=("Segoe UI", 14), pady=12).pack(fill="x")
tk.Label(root, text=tr("Pilote limité aux directives explicites. Aucun verdict global sur le projet.",
                      "Pilot limited to explicit directives. No project-wide verdict."), pady=8).pack()
view = ScrolledText(root, font=("Consolas", 11), wrap="word", padx=12)
view.pack(fill="both", expand=True)
view.tag_configure("flag", foreground="#af271a")
for item in report["files"]:
    view.insert("end", item["file"] + "\n")
    for issue in item["issues"]:
        view.insert("end", "  ! " + issue + "\n", "flag")
    for dep in item["imports"]:
        tag = "flag" if dep["forbidden"] else "normal"
        view.insert("end", f"  {dep['line']}    {dep['target']}\n", tag)
    view.insert("end", "\n")
view.configure(state="disabled")


def save():
    dest = filedialog.asksaveasfilename(defaultextension=".json", filetypes=[("JSON", "*.json")])
    if dest:
        try:
            with open(dest, "x", encoding="utf-8") as out:
                json.dump(report, out, indent=2)
        except OSError as exc:
            messagebox.showerror(title, str(exc))


tk.Button(root, text=tr("Enregistrer un nouveau rapport JSON", "Save a new JSON report"),
          command=save, pady=6).pack(pady=8)
root.mainloop()
