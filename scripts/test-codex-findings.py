"""Replay the findings of the two Codex inspections with the real program.

Usage: python scripts/test-codex-findings.py KIT_OR_PROGRAM [NUMBER ...]

KIT_OR_PROGRAM is a folder made by scripts/prepare-providers.sh, or a devdoctor
executable (then the usual DEVDOCTOR_* variables select the analyzers). Findings 1
to 9 fail on commit 3841960, findings 10 to 14 fail on commit 030d782.
Every project, Git repository and settings folder is temporary.
"""
import json, os, shutil, subprocess, sys, tempfile
from pathlib import Path

target = Path(sys.argv[1]).resolve()
tool = target if target.is_file() else target / ("devdoctor.exe" if os.name == "nt" else "devdoctor")
only = set(sys.argv[2:])
base_env = {k: v for k, v in os.environ.items() if target.is_file() or not k.upper().startswith("DEVDOCTOR_")}
base_env.update(DEVDOCTOR_LANG="en", GIT_AUTHOR_NAME="T", GIT_AUTHOR_EMAIL="t@example.invalid",
                GIT_COMMITTER_NAME="T", GIT_COMMITTER_EMAIL="t@example.invalid")
results = []


class Skip(Exception):
    pass


class Project:
    def __init__(self, tmp, files):
        self.tmp, self.root = Path(tmp).resolve(), Path(tmp).resolve() / "Mon école"
        self.settings("first")
        self.write(files)

    def settings(self, name):
        folder = self.tmp / name
        folder.mkdir(exist_ok=True)
        self.env = dict(base_env, XDG_CONFIG_HOME=str(folder), APPDATA=str(folder), HOME=str(self.tmp))

    def write(self, files):
        for name, text in files.items():
            path = self.root / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(text, encoding="utf8", newline="\n")

    def read(self, name):
        path = self.root / name
        return path.read_text(encoding="utf8") if path.exists() else None

    def run(self, *command):
        r = subprocess.run([str(c) for c in command], cwd=self.root, env=self.env, capture_output=True, timeout=180)
        return r.returncode, (r.stdout + r.stderr).decode("utf8", "replace")

    def git(self, *args):
        return self.run("git", "-c", "commit.gpgsign=false", "-c", "core.autocrlf=false", *args)

    def guard(self, *args):
        """Exit code and sorted codes of the findings."""
        r = subprocess.run([str(tool), "--project", str(self.root), "--format", "agent-json", "guard", *args],
                           env=self.env, capture_output=True, timeout=180)
        try:
            reply = json.loads(r.stdout)
        except ValueError:
            reply = {}
        return r.returncode, sorted({i["code"] for i in reply.get("issues", [])})

    def remove(self):
        """Uninstall through the local page, the only way offered to the owner."""
        import re, urllib.request
        if os.name == "nt":
            raise Skip("the removal asks for a confirmation in a Windows dialog; see TestUninstall* in internal/guard")
        home = subprocess.Popen([str(tool), "home"], env=dict(self.env, BROWSER="true", DEVDOCTOR_NO_BROWSER="1"),
                                stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True, encoding="utf8")
        try:
            url = next(m.group() for line in home.stdout if (m := re.search(r"http://127\.0\.0\.1:\d+/\w+/", line)))
            origin = url[:url.index("/", 7)]

            def call(name, **data):
                req = urllib.request.Request(url + "api/" + name, json.dumps(data).encode(),
                                             {"Content-Type": "application/json", "Origin": origin})
                body = urllib.request.urlopen(req, timeout=120).read()
                return json.loads(body) if body else {}
            wanted = next(p for p in call("home", lang="en")["projects"] if Path(p["path"]).name == self.root.name)
            call("remove", id=wanted["id"], confirm=True)
            call("quit")
        finally:
            home.kill()
            home.wait()


def case(number, title, expected):
    def register(test):
        if only and str(number) not in only:
            return test
        with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as tmp:
            try:
                actual = test(tmp)
            except Skip as e:
                print("SKIP  %s  %s (%s)" % (number, title, e))
                return test
            except Exception as e:
                actual = "%s: %s" % (type(e).__name__, e)
        ok = actual == expected
        results.append(ok)
        print("%s  %s  %s" % ("OK  " if ok else "FAIL", number, title))
        if not ok:
            print("        expected:", expected, "\n        obtained:", actual)
        return test
    return register


GO = {"go.mod": "module example.org/school\n\ngo 1.23\n",
      "domain/fee.go": "package domain\n\nvar Fee = 60\n",
      "application/pay.go": "package application\n\nvar Pay = 1\n",
      "infrastructure/db.go": "package infrastructure\n\nvar DB = 1\n"}
BAD = 'package domain\n\nimport "example.org/school/infrastructure"\n\nvar Fee = infrastructure.DB\n'
RED, ORANGE = 10, 14
STOP = "ARCH_DEPENDENCY_FORBIDDEN"


def ready(tmp, files=GO):
    p = Project(tmp, files)
    p.git("init", "-q")
    code, _ = p.guard("setup")
    assert code == 0, "setup failed: %s" % code
    p.git("add", ".")
    code, out = p.git("commit", "-qm", "base")
    assert code == 0, out
    return p


# 1. The hook judges the staged content, not the files on the disk.
@case(1, "staged mistake, corrected only on the disk: refused", ["refused", BAD.replace("infrastructure.DB", "1").replace('import "example.org/school/infrastructure"\n\n', "")])
def _(tmp):
    p = ready(tmp)
    p.write({"domain/fee.go": BAD})
    p.git("add", ".")
    p.write({"domain/fee.go": "package domain\n\nvar Fee = 1\n"})
    code, _ = p.git("commit", "-qm", "x")
    return ["accepted" if code == 0 else "refused", p.read("domain/fee.go")]


@case(1, "mistake only on the disk, clean staged content: accepted", ["accepted", BAD])
def _(tmp):
    p = ready(tmp)
    p.write({"application/pay.go": "package application\n\nvar Pay = 2\n"})
    p.git("add", ".")
    p.write({"domain/fee.go": BAD})
    code, _ = p.git("commit", "-qm", "x")
    return ["accepted" if code == 0 else "refused", p.read("domain/fee.go")]


# 2. A new settings folder is not a way to approve the rules again.
@case(2, "setup from a new settings folder: rules kept, mistake still red", [True, True, RED])
def _(tmp):
    p = ready(tmp)
    before = p.read(".devdoctor/guard.json")
    p.write({"domain/fee.go": BAD})
    p.settings("second")
    code, _ = p.guard("setup")
    kept = p.read(".devdoctor/guard.json") == before
    return [code != 0, kept, p.guard()[0]]


@case(2, "rules file deleted, then setup from a new settings folder: refused", [True, None])
def _(tmp):
    p = ready(tmp)
    (p.root / ".devdoctor/guard.json").unlink()
    p.write({"domain/fee.go": BAD})
    p.settings("second")
    code, _ = p.guard("setup")
    return [code != 0, p.read(".devdoctor/guard.json")]


# 3. Java: deleting the target does not turn it into a library.
def java(names):
    return {"src/main/java/%s/%s.java" % (n.rpartition(".")[0].replace(".", "/"), n.rpartition(".")[2]): text
            for n, text in names.items()}


for core, infra in (("", ""), ("com.acme.", "com.acme.")):
    @case(3, "Java, deleted local file, packages %sdomain and %sinfrastructure" % (core, infra), [[RED, [STOP]], [ORANGE, ["ARCH_JAVA_INCOMPLETE"]]])
    def _(tmp):
        fee = "package %sdomain; %sclass Fee {}\n"
        files = java({core + "domain.Fee": fee % (core, ""), core + "application.Pay": "package %sapplication; class Pay {}\n" % core,
                      infra + "infrastructure.Db": "package %sinfrastructure; public class Db {}\n" % infra})
        p = ready(tmp, files)
        p.write(java({core + "domain.Fee": fee % (core, "import %sinfrastructure.Db; " % infra)}))
        first = list(p.guard())
        (p.root / next(n for n in files if n.endswith("Db.java"))).unlink()
        return [first, list(p.guard())]


# 4. One namespace shared by two folders: the owner file decides.
def shared(tmp, ext, clean, bad, infra):
    p = ready(tmp, {"domain/Fee." + ext: clean, "application/Pay." + ext: clean.replace("Fee", "Pay").replace(".Domain", ".Application"), "infrastructure/Db." + ext: infra})
    p.write({"domain/Fee." + ext: bad})
    return list(p.guard())


for text in ("Db f;", "object f = new Db();"):
    @case(4, "C#, shared namespace: " + text, [RED, [STOP]])
    def _(tmp):
        return shared(tmp, "cs", "namespace App;\npublic class Fee { }\n", "namespace App;\npublic class Fee { %s }\n" % text,
                      "namespace App;\npublic class Db { }\n")
for text in ("private Db $f;", "function f() { return new Db(); }"):
    @case(4, "PHP, shared namespace: " + text, [RED, [STOP]])
    def _(tmp):
        return shared(tmp, "php", "<?php\nnamespace App;\nclass Fee { }\n", "<?php\nnamespace App;\nclass Fee { %s }\n" % text,
                      "<?php\nnamespace App;\nclass Db { }\n")


# 5. C#: a qualified name below a project root must exist.
@case(5, "C#, App.Missing.Db", [ORANGE, ["ARCH_CSHARP_INCOMPLETE"]])
def _(tmp):
    return shared(tmp, "cs", "namespace App.Domain;\npublic class Fee { }\n",
                  "namespace App.Domain;\npublic class Fee { App.Missing.Db f; }\n", "namespace App.Infrastructure;\npublic class Db { }\n")


# 6. Dart: a generated-looking suffix proves nothing.
@case(6, "Dart, absent.config.dart", [ORANGE, ["ARCH_DART_INCOMPLETE"]])
def _(tmp):
    p = ready(tmp, {"pubspec.yaml": "name: school\n", "lib/domain/fee.dart": "class Fee {}\n",
                      "lib/application/pay.dart": "class Pay {}\n", "lib/infrastructure/db.dart": "class Db {}\n"})
    p.write({"lib/domain/fee.dart": "import '../infrastructure/absent.config.dart';\nclass Fee {}\n"})
    return list(p.guard())


# 7. A client variable that may reach two routes of the same verb.
def routes(tmp, server, call):
    p = Project(tmp, {"backend/server.ts": "import express from 'express';\nconst app = express();\n" + server,
                      "frontend/app.ts": call})
    r = subprocess.run([str(tool), "--project", str(p.root), "--format", "agent-json", "audit", "routes"],
                       env=p.env, capture_output=True, timeout=120)
    report = json.loads(r.stdout)
    report = report["result"]
    return [sorted({o["code"] for o in report.get("unresolved") or []}), len(report.get("matched") or [])]


ID, CLOSE = "app.post('/m/:id', (q, r) => r.json({}));\n", "app.post('/m/close', (q, r) => r.json({}));\n"


@case(7, "variable segment, a literal route of the same verb competes", [["CLIENT_DYNAMIC"], 0])
def _(tmp):
    return routes(tmp, ID + CLOSE, "fetch(`/m/${action}`, {method: 'POST'});\n")


@case(7, "variable segment, one possible route: contract still checked", [[], 1])
def _(tmp):
    return routes(tmp, ID + CLOSE.replace("post", "get"), "fetch(`/m/${action}`, {method: 'POST'});\n")


# 8. Uninstalling gives back what the owner had.
@case(8, "personal SKILL.md, assistants disabled or not: kept", ["mine\n", "mine\n"])
def _(tmp):
    skill = ".claude/skills/devdoctor/SKILL.md"
    p = Project(tmp, dict(GO, **{skill: "mine\n"}))
    p.git("init", "-q")
    assert p.guard("setup")[0] == 0
    installed = p.read(skill)
    p.remove()
    return [installed, p.read(skill)]


@case(8, "existing .devdoctor/.gitignore: kept and restored", [True, "private/\n"])
def _(tmp):
    p = Project(tmp, dict(GO, **{".devdoctor/.gitignore": "private/\n"}))
    p.git("init", "-q")
    assert p.guard("setup")[0] == 0
    installed = p.read(".devdoctor/.gitignore")
    p.remove()
    return ["private/" in installed, p.read(".devdoctor/.gitignore")]


# 9. A hook of another program that uses the same word.
@case(9, "foreign agent-hook command in the same group: kept", [True, True, True])
def _(tmp):
    other = {"matcher": "x", "hooks": [{"type": "command", "command": "other-tool", "args": ["agent-hook"]},
                                       {"type": "command", "command": "echo mine"}]}
    text = json.dumps({"model": "x", "hooks": {"Stop": [other]}})
    p = Project(tmp, dict(GO, **{".claude/settings.local.json": text}))
    p.git("init", "-q")
    assert p.guard("setup")[0] == 0
    installed = json.loads(p.read(".claude/settings.local.json"))["hooks"]["Stop"]
    p.remove()
    return [installed[0] == other, len(installed) == 2, p.read(".claude/settings.local.json") == text]


# Second inspection (commit 030d782).
# 10. The commit selects the analyzers, even when the disk has no such file left.
def layered(ext, clean, bad, infra, folder="", more=None):
    files = {folder + "domain/fee." + ext: clean % "domain", folder + "application/pay." + ext: clean % "application",
             folder + "infrastructure/db." + ext: infra}
    return dict(files, **(more or {})), {folder + "domain/fee." + ext: bad}


SCRIPT = "export const %s = 1;\n"
LANGUAGES = {
    "Go": (GO, {"domain/fee.go": BAD}),
    "Java": ({"domain/Fee.java": "package app.domain; class Fee {}\n", "application/Pay.java": "package app.application; class Pay {}\n",
              "infrastructure/Db.java": "package app.infrastructure; public class Db {}\n"},
             {"domain/Fee.java": "package app.domain; import app.infrastructure.Db; class Fee { Db db; }\n"}),
    "C#": layered("cs", "namespace App.%s; class C { }\n", "namespace App.domain; class C { App.Infrastructure.Db f; }\n", "namespace App.Infrastructure; public class Db { }\n"),
    "PHP": layered("php", "<?php namespace App\\%s; class C { }\n", "<?php namespace App\\domain; use App\\Infrastructure\\Db; class C { }\n", "<?php namespace App\\Infrastructure; class Db { }\n"),
    "Dart": layered("dart", "class C { } // %s\n", "import '../infrastructure/db.dart';\nclass C { }\n", "class Db { }\n", "lib/", {"pubspec.yaml": "name: school\n"}),
    "Python": layered("py", "NAME = '%s'\n", "from infrastructure.db import DB\n", "DB = 1\n"),
    "TypeScript": layered("ts", SCRIPT, "import {db} from '../infrastructure/db';\nexport const fee = db;\n", SCRIPT % "db", "src/"),
    "JavaScript": layered("js", SCRIPT, "import {db} from '../infrastructure/db.js';\nexport const fee = db;\n", SCRIPT % "db", "src/"),
    "Vue": layered("vue", "<script setup>const a = '%s'</script>\n", "<script setup>import Db from '../infrastructure/db.vue'</script>\n", "<script setup>const b = 1</script>\n", "src/"),
    "Svelte": layered("svelte", "<script>const a = '%s'</script>\n", "<script>import Db from '../infrastructure/db.svelte'</script>\n", "<script>const b = 1</script>\n", "src/"),
}
for language, (files, change) in LANGUAGES.items():
    @case(10, language + ", sources only in the index: refused, then red on the disk", ["refused", STOP, RED])
    def _(tmp):
        p = ready(tmp, files)
        p.write(change)
        p.git("add", ".")
        for name in files:
            (p.root / name).unlink()
        code, _ = p.git("commit", "-qm", "x")
        judged = p.guard("git-hook")[1]
        p.git("checkout", "--", ".")
        return ["accepted" if code == 0 else "refused", ",".join(judged), p.guard()[0]]


# 11. Another library of the same publisher proves nothing.
@case(11, "Java, com.acme.data missing beside the library com.acme.utils", [[RED, [STOP]], [ORANGE, ["ARCH_JAVA_INCOMPLETE"]], [0, []]])
def _(tmp):
    pom = ("<project><groupId>com.acme.shop</groupId><artifactId>shop</artifactId><dependencies><dependency><groupId>com.acme.utils</groupId>"
           "<artifactId>utils</artifactId><version>1</version></dependency></dependencies></project>\n")
    policy = {"src/main/java/com/acme/shop/%s/A.java" % n: "package com.acme.shop.%s; class A {}\n" % n for n in ("domain", "application", "infrastructure")}
    fee, db = "src/main/java/com/acme/shop/domain/Fee.java", "src/main/java/com/acme/data/Db.java"
    p = Project(tmp, dict(policy, **{"pom.xml": pom, fee: "package com.acme.shop.domain; class Fee {}\n", db: "package com.acme.data; public class Db {}\n"}))
    # The package outside the layers is part of the forbidden one.
    p.guard("setup")
    rules = json.loads(p.read(".devdoctor/guard.json"))
    layer, data = '"src/main/java/com/acme/shop/infrastructure/**"', '"src/main/java/com/acme/data/**"'
    assert layer in rules["policy"], rules["policy"]
    rules["policy"] = rules["policy"].replace(layer, "[" + layer + ", " + data + "]" if "[" + layer not in rules["policy"] else layer + ", " + data)
    for entry in p.tmp.glob("first/VolcanoTech/DevDoctor/Projects/*.json"):
        saved = json.loads(entry.read_text(encoding="utf8"))
        saved["config"] = rules
        entry.write_text(json.dumps(saved), encoding="utf8")
    p.write({".devdoctor/guard.json": json.dumps(rules)})
    p.write({fee: "package com.acme.shop.domain; import com.acme.data.Db; class Fee { Db db; }\n"})
    out = [list(p.guard())]
    # The approved folder alone would settle it: the check must also hold for a
    # package that no rule mentions.
    (p.root / db).unlink()
    p.write({fee: "package com.acme.shop.domain; import com.acme.store.Db; class Fee { Db db; }\n"})
    out.append(list(p.guard()))
    p.write({fee: "package com.acme.shop.domain; import com.acme.utils.Money; class Fee { Money m; }\n"})
    return out + [list(p.guard())]


# 12. Permissions of personal files.
@case(12, "settings.local.json in mode 0600: same mode after installation and removal", ["0o600"] * 3)
def _(tmp):
    if os.name == "nt":
        raise Skip("Windows uses access lists; see TestWindowsAccessListIsKept in internal/guard")
    name = ".claude/settings.local.json"
    p = Project(tmp, dict(GO, **{name: "{}\n"}))
    p.git("init", "-q")
    mode = lambda: oct((p.root / name).stat().st_mode & 0o777)
    (p.root / name).chmod(0o600)
    out = [mode()]
    assert p.guard("setup")[0] == 0
    out.append(mode())
    p.remove()
    return out + [mode()]


# 13. Edited rules are not approved, and not deleted either.
@case(13, "edited guard.json: red, then kept by the removal", [RED, True])
def _(tmp):
    p = ready(tmp)
    rules = json.loads(p.read(".devdoctor/guard.json"))
    rules["accepted"].append({"code": STOP, "file": "domain/fee.go", "count": 1})
    text = json.dumps(rules, indent=1)
    p.write({".devdoctor/guard.json": text})
    code, found = p.guard()
    assert found == ["RULES_CHANGED"], found
    p.remove()
    return [code, p.read(".devdoctor/guard.json") == text]


# 14. A name is not a proof.
@case(14, "variable called id, two possible routes: only the literal call is resolved", [["CLIENT_DYNAMIC"], 1])
def _(tmp):
    return routes(tmp, CLOSE + ID, "function send(id) {\n  return fetch(`/m/${id}`, {method: 'POST'});\n}\nsend('close');\n")


@case(14, "number, constant and concrete identifier: resolved", [[], 1])
def _(tmp):
    return routes(tmp, CLOSE + ID, "const one = '42';\nfetch(`/m/${one}`, {method: 'POST'});\nfetch('/m/43', {method: 'POST'});\n"
                                   "export const load = (id: number) => fetch(`/m/${id}`, {method: 'POST'});\n")


print("\n%d of %d checks pass" % (sum(results), len(results)))
sys.exit(0 if all(results) else 1)
