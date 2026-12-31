"""Run the real assistants against a fake local model and watch the DevDoctor hook.

Usage: python scripts/test-real-assistants.py KIT [claude codex copilot cursor]

The programs are the published ones (npm). Only the model is simulated: it always
answers "done" and never fixes anything. No account, no key, no outside network.
A red project must send the problems back once, then let the turn end.
Cursor is a desktop application: only its documented protocol is replayed, with
the command of the installed file and the shell that Cursor uses.
"""
import http.server, json, os, shutil, subprocess, sys, tempfile, threading
from pathlib import Path

kit = Path(sys.argv[1]).resolve()
tool = kit / ("devdoctor.exe" if os.name == "nt" else "devdoctor")
wanted = sys.argv[2:] or ["claude", "codex", "copilot", "cursor"]
requests, failures = [], 0


class Model(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *_):
        pass

    def reply(self, body, kind):
        data = body.encode()
        self.send_response(200)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_HEAD(self):
        self.reply("", "text/plain")

    def do_GET(self):
        self.reply(json.dumps({"object": "list", "data": [{"id": "fake", "object": "model"}], "models": []}), "application/json")

    def do_POST(self):
        raw = self.rfile.read(int(self.headers.get("Content-Length") or 0))
        if self.headers.get("Transfer-Encoding", "").lower() == "chunked":
            while size := int(self.rfile.readline().strip() or b"0", 16):
                raw += self.rfile.read(size)
                self.rfile.readline()
            self.rfile.readline()
        path = self.path.split("?")[0]
        if self.headers.get("Content-Encoding") == "zstd":
            raw = b""
        text = raw.decode("utf8", "replace")
        events = []
        if path.endswith("/count_tokens"):
            return self.reply('{"input_tokens": 1}', "application/json")
        requests.append((path, text))
        if path.endswith("/messages"):
            message = {"id": "msg_1", "type": "message", "role": "assistant", "model": "fake", "content": [], "stop_reason": None, "stop_sequence": None, "usage": {"input_tokens": 1, "output_tokens": 1}}
            if '"stream":true' not in text.replace(" ", ""):
                return self.reply(json.dumps(dict(message, content=[{"type": "text", "text": "done"}], stop_reason="end_turn")), "application/json")
            events = [("message_start", {"message": message}), ("content_block_start", {"index": 0, "content_block": {"type": "text", "text": ""}}),
                      ("content_block_delta", {"index": 0, "delta": {"type": "text_delta", "text": "done"}}), ("content_block_stop", {"index": 0}),
                      ("message_delta", {"delta": {"stop_reason": "end_turn", "stop_sequence": None}, "usage": {"output_tokens": 1}}), ("message_stop", {})]
        elif path.endswith("/responses"):
            item = {"type": "message", "role": "assistant", "id": "m1", "status": "completed", "content": [{"type": "output_text", "text": "done", "annotations": []}]}
            usage = {"input_tokens": 1, "input_tokens_details": None, "output_tokens": 1, "output_tokens_details": None, "total_tokens": 2}
            events = [("response.created", {"response": {"id": "r1"}}), ("response.output_item.done", {"output_index": 0, "item": item}),
                      ("response.completed", {"response": {"id": "r1", "status": "completed", "output": [item], "usage": usage}})]
        elif path.endswith("/chat/completions"):
            chunk = {"id": "c1", "object": "chat.completion.chunk", "created": 1, "model": "fake"}
            parts = [dict(chunk, choices=[{"index": 0, "delta": {"role": "assistant", "content": "done"}, "finish_reason": None}]),
                     dict(chunk, choices=[{"index": 0, "delta": {}, "finish_reason": "stop"}], usage={"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2})]
            return self.reply("".join("data: %s\n\n" % json.dumps(p) for p in parts) + "data: [DONE]\n\n", "text/event-stream")
        self.reply("".join("event: %s\ndata: %s\n\n" % (n, json.dumps(dict(d, type=n))) for n, d in events), "text/event-stream")


class Server(http.server.ThreadingHTTPServer):
    def handle_error(self, *_):
        pass  # an assistant that ends without closing its connection


server = Server(("127.0.0.1", 0), Model)
threading.Thread(target=server.serve_forever, daemon=True).start()
base = "http://127.0.0.1:%d" % server.server_port
CLEAN = {"go.mod": "module example.org/school\n\ngo 1.23\n", "domain/fee.go": "package domain\n\nvar Fee = 60\n",
         "application/pay.go": "package application\n\nvar Pay = 1\n", "infrastructure/db.go": "package infrastructure\n\nvar DB = 1\n"}
BAD = 'package domain\n\nimport "example.org/school/infrastructure"\n\nvar Fee = infrastructure.DB\n'
MARK = "domain/fee.go:3"

for name in wanted:
    program = shutil.which("powershell" if os.name == "nt" else "sh") if name == "cursor" else shutil.which(name)
    if not program:
        failures += 1
        print("FAIL %s is not installed" % name)
        continue
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as tmp:
        tmp = Path(tmp).resolve()
        root, home = tmp / "Mon école", tmp / "home"
        (home / ".codex").mkdir(parents=True)
        for file, text in CLEAN.items():
            (root / file).parent.mkdir(parents=True, exist_ok=True)
            (root / file).write_text(text, encoding="utf8", newline="\n")
        keep = ("PATH", "SYSTEMROOT", "SYSTEMDRIVE", "WINDIR", "COMSPEC", "PATHEXT", "TEMP", "TMP", "PROGRAMFILES", "PROGRAMDATA", "NUMBER_OF_PROCESSORS", "LANG", "SHELL", "GOROOT", "GOCACHE", "GOPATH", "LOCALAPPDATA", "PROCESSOR_ARCHITECTURE")
        env = {k: v for k, v in os.environ.items() if k.upper() in keep}
        env.update(HOME=str(home), USERPROFILE=str(home), XDG_CONFIG_HOME=str(home / "config"), APPDATA=str(home / "config"), NO_PROXY="*", no_proxy="*",
                   GOCACHE=env.get("GOCACHE") or str(tmp / "gocache"), GOFLAGS="-mod=mod",
                   ANTHROPIC_BASE_URL=base, ANTHROPIC_API_KEY="fake", CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC="1", DISABLE_AUTOUPDATER="1", FAKE_KEY="fake",
                   COPILOT_OFFLINE="true", COPILOT_PROVIDER_BASE_URL=base + "/v1", COPILOT_MODEL="fake", COPILOT_PROVIDER_API_KEY="fake", COPILOT_HOME=str(home / ".copilot"),
                   CODEX_HOME=str(home / ".codex"))
        os.makedirs(env["XDG_CONFIG_HOME"], exist_ok=True)
        subprocess.run(["git", "init", "-q", str(root)], check=True)
        toml = lambda v: json.dumps(str(v), ensure_ascii=False)
        (home / ".codex/config.toml").write_text(
            'model = "fake"\nmodel_provider = "local"\napproval_policy = "never"\nsandbox_mode = "read-only"\n[model_providers.local]\nname = "local"\nbase_url = "%s/v1"\nenv_key = "FAKE_KEY"\nwire_api = "responses"\n[projects.%s]\ntrust_level = "trusted"\n' % (base, toml(root)), encoding="utf8")
        (home / ".copilot").mkdir()
        (home / ".copilot/config.json").write_text(json.dumps({"trusted_folders": [str(root)], "trustedFolders": [str(root)]}), encoding="utf8")
        (home / ".claude.json").write_text(json.dumps({"hasCompletedOnboarding": True, "projects": {str(root): {"hasTrustDialogAccepted": True}, root.as_posix(): {"hasTrustDialogAccepted": True}}}), encoding="utf8")

        def devdoctor(*args):
            r = subprocess.run([str(tool), "--project", str(root), "--format", "agent-json", "guard", *args], env=env, capture_output=True, timeout=180)
            return r.returncode, r.stdout.decode("utf8", "replace")
        # Installed for the assistant found here: its folder exists in this home.
        (home / ".cursor").mkdir()
        for folder in (".claude", ".codex", ".copilot", ".cursor"):
            if folder != "." + name and folder != ".claude":
                shutil.move(home / folder, tmp / folder[1:]) if (home / folder).exists() else None
        code, out = devdoctor("setup")
        assert code == 0, out
        hook = {"claude": ".claude/settings.local.json", "codex": ".codex/hooks.json", "copilot": ".github/hooks/devdoctor.json", "cursor": ".cursor/hooks.json"}[name]
        assert (root / hook).exists(), "%s not installed" % hook

        def seen_by_devdoctor():
            for f in (home / "config").rglob("*.activity"):
                return json.loads(f.read_text(encoding="utf8")).get("seen", {})
            return {}

        if name == "cursor":
            line = json.loads((root / hook).read_text(encoding="utf8"))["hooks"]["stop"][0]["command"]

            def stop(loops, status="completed"):
                args = [program, "-NoProfile", "-Command", line] if os.name == "nt" else [program, "-c", line]
                r = subprocess.run(args, cwd=root, env=dict(env, CURSOR_VERSION="2", CURSOR_PROJECT_DIR=str(root)), capture_output=True, timeout=240,
                                   input=json.dumps({"hook_event_name": "stop", "status": status, "loop_count": loops, "workspace_roots": [str(root)]}).encode())
                return json.loads(r.stdout.decode("utf8", "replace").strip() or "{}")
            green = stop(0)
            (root / "domain/fee.go").write_text(BAD, encoding="utf8", newline="\n")
            replies = [stop(0), stop(1), stop(0, "aborted")]
            sent = [MARK in r.get("followup_message", "") for r in replies]
            ok = "followup_message" not in green and sent == [True, False, False] and name in seen_by_devdoctor()
            failures += not ok
            print("OK  " if ok else "FAIL", "Cursor protocol (simulated) | red: problems sent back once: %s | seen by DevDoctor: %s" % (sent, sorted(seen_by_devdoctor())))
            if not ok:
                print(green, replies)
            continue

        command = {"claude": [program, "-p", "hello", "--model", "fake"],
                   "codex": [program, "exec", "--dangerously-bypass-hook-trust", "hello"],
                   "copilot": [program, "-p", "hello", "--allow-all-tools", "--no-color"]}[name]

        def turn(command=command):
            requests.clear()
            r = subprocess.run(command, cwd=root, env=env, stdin=subprocess.DEVNULL, capture_output=True, timeout=240)
            main = [t for p, t in requests if "hello" in t]
            return main, r.returncode, (r.stdout + r.stderr).decode("utf8", "replace")
        version = subprocess.run([program, "--version"], env=env, capture_output=True, text=True).stdout.strip().splitlines()[0]
        if name == "codex":
            # Codex skips a hook that its user has not approved: DevDoctor must not claim the contrary.
            turn([a for a in command if "bypass" not in a])
            if seen_by_devdoctor():
                failures += 1
                print("FAIL codex ran a hook that nobody approved")
        green, _, log1 = turn()
        (root / "domain/fee.go").write_text(BAD, encoding="utf8", newline="\n")
        red, _, log2 = turn()
        sent = [MARK in t for t in red]
        seen = seen_by_devdoctor()
        ok = len(green) == 1 and not any(MARK in t for t in green) and sent == [False, True] and name in seen
        failures += not ok
        print("OK  " if ok else "FAIL", version, "| green: %d model call(s) | red: problems sent back once: %s | seen by DevDoctor: %s" % (len(green), sent, sorted(seen)))
        if not ok:
            print(log1[-1500:], "\n-----\n", log2[-1500:], [p for p, _ in requests])
sys.exit(1 if failures else 0)
