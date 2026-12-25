"""Static HTTP guard proof on exact disposable checkouts; never runs project code."""
import argparse
import hashlib
import json
import subprocess
import time
from pathlib import Path

PILOTS = {
    "edusync": {
        "digest": "4b4b972c94e93365996f1774ff001f4b90aba4e3e355f19663d101f4055eb4ae",
        "base": "cf47fa76636367d8d513d4fb29b21650b51e7ef5",
        "probe": "backend/src/edusync/modules/schooling/application/devdoctor_http_probe.py",
        "bad": 'import httpx\nfrom urllib import request\nfrom urllib.parse import urlparse\n',
        "fixed": 'from urllib.parse import urlparse\n\ndef request_via_port(port, url):\n    return port.request(url)\n',
        "expected": {"ARCH_IMPORT_FORBIDDEN": 2},
    },
    "scpt": {
        "digest": "c479c1534ccc25116aa235da0cc14a7ec99bd1cd0fd686c687bcdf4cf6b98445",
        "base": "e1a849dae23ff2b389db03e720dc48757d0d509c",
        "probe": "src/contexts/projects/application/devdoctor_http_probe.ts",
        "bad": 'import axios from "axios";\nexport const r = fetch("https://example.invalid");\nexport const s = new globalThis.XMLHttpRequest();\n',
        "fixed": 'export function request(port: { request(url: string): unknown }, url: string) { return port.request(url); }\n',
        "expected": {"ARCH_IMPORT_FORBIDDEN": 1, "ARCH_HTTP_FORBIDDEN": 2},
    },
}

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--pilot", choices=PILOTS, required=True)
    parser.add_argument("--project", type=Path, required=True)
    parser.add_argument("--devdoctor", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    root, binary = (p.resolve(strict=True) for p in (args.project, args.devdoctor))
    out = args.output.resolve()
    spec = PILOTS[args.pilot]
    policy = Path(__file__).with_name(args.pilot + "_http_policy.yaml").resolve(strict=True)
    digest = hashlib.sha256(policy.read_bytes()).hexdigest()
    if digest != spec["digest"]:
        parser.error("pilot-specific policy digest mismatch")
    def git(*cmd):
        return subprocess.check_output(["git", *cmd], cwd=root, text=True).strip()
    if git("rev-parse", "HEAD") != spec["base"] or git("status", "--porcelain"):
        parser.error("use the exact clean disposable checkout")
    if out.is_relative_to(root) or binary.is_relative_to(root):
        parser.error("binary and output must remain outside the checkout")
    probe = root / spec["probe"]
    if probe.exists() or probe.is_symlink() or not probe.parent.is_dir():
        parser.error("unsafe probe path")
    out.mkdir(parents=True, exist_ok=False)
    measurements = {}
    def scan(stage, kind, expected_exit):
        start = time.monotonic()
        result = subprocess.run([str(binary), "--project", str(root), "--base", spec["base"],
                                 "--format", "agent-json", "architecture", kind, str(policy), digest],
                                capture_output=True, cwd=root)
        elapsed = round(time.monotonic() - start, 3)
        (out / (stage + ".json")).write_bytes(result.stdout)
        if result.returncode != expected_exit:
            raise RuntimeError(f"{stage}: exit {result.returncode}, expected {expected_exit}")
        measurements[stage] = {"seconds": elapsed, "stdout_bytes": len(result.stdout), "exit": result.returncode}
        return json.loads(result.stdout)["result"]
    clean = scan("clean", "repair", 0)
    created = False
    try:
        with probe.open("x", encoding="utf-8") as f:
            created = True
            f.write(spec["bad"])
        full = scan("bad-full", "delta", 10)
        bad = scan("bad-brief", "repair", 10)
        actual = {code: sum(x["code"] == code for x in bad["actions"]) for code in spec["expected"]}
        assert actual == spec["expected"] and bad["new_count"] == len(full["new"]) == sum(actual.values())
        assert all(x["file"] == spec["probe"] for x in bad["actions"])
        assert bad["existing_count"] == clean["existing_count"]
        probe.write_text(spec["fixed"], encoding="utf-8")
        fixed = scan("fixed", "repair", 0)
        assert fixed["new_count"] == 0 and fixed["existing_count"] == clean["existing_count"]
    finally:
        if created:
            probe.unlink(missing_ok=True)
    assert not git("status", "--porcelain")
    data = {"pilot": args.pilot, "base": spec["base"], "policy_sha256": digest,
            "files": clean["checked_files"], "existing_signals": clean["existing_count"],
            "new_before": bad["new_count"], "new_after": fixed["new_count"],
            "detected": actual, "measurements": measurements,
            "compact_reduction_percent": round(100 * (1 - measurements["bad-brief"]["stdout_bytes"] /
                                                       measurements["bad-full"]["stdout_bytes"]), 2),
            "project_code_executed": False, "network_calls_executed": False, "ai_tokens_measured": False,
            "clean_after": True}
    (out / "metrics.json").write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(data, indent=2))

if __name__ == "__main__":
    main()
