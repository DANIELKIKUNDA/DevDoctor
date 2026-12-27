#!/usr/bin/env python3
"""Reproducible offline synthetic architecture benchmark; never execute fixture code."""
import argparse
import ctypes
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import platform
import statistics
import subprocess
import tempfile
import threading
import time


def run_git(root, *args):
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith("GIT_")}
    env.update(GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL=os.devnull)
    return subprocess.check_output(
        ["git", "-c", "core.hooksPath=" + os.devnull, *args],
        cwd=root, env=env, text=True, stderr=subprocess.STDOUT
    ).strip()


def fixture(directory, identical=False, opaque_resources=800):
    root = directory / "projet synthétique école"
    root.mkdir()
    groups = ["domain", "application", "infrastructure", "interfaces"]

    def write(rel, content):
        path = root / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8", newline="\n")

    for layer in groups:
        for i in range(158):
            # Distinct files and predictable imports; include functions, constants,
            # and read-only business-like calculations without executing any of them.
            source = f"""from domain import model_000
from decimal import Decimal
from datetime import date

LIMIT = Decimal("{i + 1}")
def validate_{i}(amount: Decimal, today: date) -> bool:
    if not amount or today.year < 2000:
        return False
    return amount <= LIMIT

class Record{i}:
    def __init__(self, amount):
        self.amount = amount
    def total(self):
        return self.amount + LIMIT
"""
            if layer == "application" and i < 2:
                source += "violation = 'SELECT id FROM pupils'\n"
            write(f"src/{layer}/model_{i:03}.py", source)
        for i in range(40):
            write(f"web/{layer}/record_{i:03}.ts", f"""
import {{ constant0 }} from "../domain/record_000";
export const constant{i} = {i};
export function total(n: number) {{ return n + constant{i}; }}
""")
    # Opaque regular resources are deliberately numerous (baseline projection
    # creates empty placeholders). This is not derived from a real project.
    for i in range(opaque_resources):
        write(f"assets/group_{i // 40:02}/res_{i:04}.dat", (f"fictitious {i}\n" * 30))
    # Git settings isolated; no hooks or remote. Pin the committed bytes.
    run_git(root, "init", "-b", "main")
    run_git(root, "config", "user.name", "DevDoctor Benchmark")
    run_git(root, "config", "user.email", "fixture@example.invalid")
    run_git(root, "config", "core.autocrlf", "false")
    run_git(root, "add", ".")
    run_git(root, "commit", "-m", "deterministic fictitious baseline")
    base = run_git(root, "rev-parse", "HEAD")
    # A dirty worktree: one preexisting issue, one resolved, one new.
    p = root / "src/application/model_001.py"
    p.write_text(p.read_text(encoding="utf-8").replace(
        "violation = 'SELECT id FROM pupils'\n", ""), encoding="utf-8", newline="\n")
    p = root / "src/application/model_002.py"
    with p.open("a", encoding="utf-8", newline="\n") as f:
        f.write("violation = 'SELECT name FROM pupils'\n")
    if identical:
        run_git(root, "restore", "--worktree", "--", "src")
    policy = directory / "approved.yaml"
    policy.write_text(
        "version: 1\nrequire_coverage: true\npython_roots: [\"src\"]\n"
        "typescript_ast: true\ngroups:\n" +
        "".join(f'  {g}:\n    paths: ["src/{g}/**", "web/{g}/**"]\n' for g in groups) +
        'rules:\n  application:\n    deny: ["infrastructure"]\n    deny_python_sql: true\n',
        encoding="utf-8", newline="\n")
    return root, base, policy, hashlib.sha256(policy.read_bytes()).hexdigest()


def working_set(process):
    if os.name != "nt":
        return None

    class Counters(ctypes.Structure):
        _fields_ = [
            ("cb", ctypes.c_ulong), ("PageFaultCount", ctypes.c_ulong),
            *[(key, ctypes.c_size_t) for key in (
                "PeakWorkingSetSize", "WorkingSetSize", "QuotaPeakPagedPoolUsage",
                "QuotaPagedPoolUsage", "QuotaPeakNonPagedPoolUsage",
                "QuotaNonPagedPoolUsage", "PagefileUsage", "PeakPagefileUsage")]
        ]

    counters = Counters()
    counters.cb = ctypes.sizeof(counters)
    if ctypes.windll.psapi.GetProcessMemoryInfo(
        ctypes.c_void_p(int(process._handle)), ctypes.byref(counters), counters.cb
    ):
        return counters.PeakWorkingSetSize / (1024 ** 2)
    return None


def machine():
    data = {"platform": platform.platform(), "machine": platform.machine(),
            "logical_cpus": os.cpu_count(), "processor": platform.processor(),
            "python": platform.python_version()}
    if os.name == "nt":
        class Memory(ctypes.Structure):
            _fields_ = [("length", ctypes.c_ulong), ("load", ctypes.c_ulong)] + [
                (name, ctypes.c_ulonglong) for name in
                ("total_phys", "avail_phys", "total_page", "avail_page", "total_virt",
                 "avail_virt", "avail_ext_virt")]
        mem = Memory()
        mem.length = ctypes.sizeof(mem)
        if ctypes.windll.kernel32.GlobalMemoryStatusEx(ctypes.byref(mem)):
            data["physical_ram_gib"] = round(mem.total_phys / (1024**3), 2)
    return data


def scan(binary, fixture_args, profiled, identical=False):
    root, base, policy, digest = fixture_args
    args = [str(binary.resolve()), "--project", str(root), "--base", base,
            "--format", "agent-json", "architecture", "repair", str(policy), digest]
    if profiled:
        args.append("--timings")
    start = time.perf_counter()
    with subprocess.Popen(args, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                          encoding="utf-8", cwd=root.parent) as p:
        peaks = []
        stopped = threading.Event()

        def sample():
            while not stopped.is_set():
                value = working_set(p)
                if value is not None:
                    peaks.append(value)
                stopped.wait(.05)

        thread = threading.Thread(target=sample)
        if os.name == "nt":
            thread.start()
        try:
            stdout, stderr = p.communicate(timeout=180)
        finally:
            stopped.set()
            if os.name == "nt":
                thread.join()
            if p.poll() is None:
                p.kill()
                p.wait()
    elapsed = time.perf_counter() - start
    payload = json.loads(stdout)
    result = payload.get("result", {})
    expected = (792, 2, 0, 0) if identical else (792, 1, 1, 1)
    if p.returncode != (0 if identical else 10) or payload.get("status") != ("pass" if identical else "failed") or (
        result.get("checked_files"), result.get("existing_count"),
        result.get("new_count"), result.get("resolved_count")
    ) != expected:
        raise RuntimeError(f"Unexpected result: {p.returncode} {stdout} {stderr}")
    row = {"wall_seconds": round(elapsed, 4)}
    if peaks:
        row["sampled_peak_devdoctor_working_set_mib"] = round(max(peaks), 3)
    if profiled:
        row["timing"] = json.loads(stderr)
        if row["timing"].get("command") != "architecture.timings":
            raise RuntimeError("Missing timing report")
    elif stderr.strip():
        raise RuntimeError(f"Unexpected stderr: {stderr}")
    return payload, row


def same_legacy_projection(before, after, allow_additive, strict_rc3=False):
    if not allow_additive and not strict_rc3:
        return before == after
    spec = importlib.util.spec_from_file_location("approved_benchmark", Path(__file__).with_name("benchmark-approved.py"))
    helper = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(helper)
    if strict_rc3:
        return helper.equal_rc3(before, after)
    # Compare every old scalar/array/object. New advisory entries are additive
    # human guidance, not findings; all old entries must remain unchanged.
    def old_fields_equal(old, new, key=""):
        if isinstance(old, dict):
            return isinstance(new, dict) and all(
                k in new and old_fields_equal(v, new[k], k) for k, v in old.items())
        if isinstance(old, list) and key == "advisories":
            return isinstance(new, list) and all(any(helper.advisory_equal(item, candidate) for candidate in new) for item in old)
        if isinstance(old, list):
            return isinstance(new, list) and len(old) == len(new) and all(
                old_fields_equal(a, b) for a, b in zip(old, new))
        return old == new
    return old_fields_equal(before, after)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--before", type=Path, required=True)
    parser.add_argument("--after", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--rounds", type=int, default=3)
    parser.add_argument("--allow-additive-advisories", action="store_true")
    parser.add_argument("--allow-document-advisory-refinement", action="store_true")
    parser.add_argument("--identical", action="store_true")
    parser.add_argument("--opaque-resources", type=int, default=800)
    args = parser.parse_args()
    if not 2 <= args.rounds <= 10:
        parser.error("rounds must be between 2 and 10")
    if not 0 <= args.opaque_resources <= 5000:
        parser.error("opaque resources must be between 0 and 5000")
    if not os.environ.get("DEVDOCTOR_TYPESCRIPT_MODULE"):
        parser.error("trusted TypeScript provider required outside fixture")
    with tempfile.TemporaryDirectory(prefix="dd-rc3-benchmark-") as tmp:
        inputs = fixture(Path(tmp), args.identical, args.opaque_resources)
        rows = {"before": [], "after": []}
        old = new = None
        # Alternate order to reduce warm OS-cache bias. Timed scan for each
        # binary uses its normal CLI; separately verify instrumented output.
        for i in range(args.rounds):
            for label in (["before", "after"] if i % 2 == 0 else ["after", "before"]):
                binary = args.before if label == "before" else args.after
                payload, row = scan(binary, inputs, False, args.identical)
                prior = old if label == "before" else new
                if prior is not None and payload != prior:
                    raise RuntimeError("Repeated scan results changed")
                if label == "before":
                    old = payload
                else:
                    new = payload
                rows[label].append(row)
            if not same_legacy_projection(old, new, args.allow_additive_advisories, args.allow_document_advisory_refinement):
                raise RuntimeError("Comparison changed legacy findings or result")
        profiled, measured = scan(args.after, inputs, True, args.identical)
        if profiled != new:
            raise RuntimeError("Profiling changed the architecture result")
        report = {
            "fixture": {"python": 632, "typescript": 160, "opaque_resources": args.opaque_resources, "identical": args.identical,
                        "project_code_executed": False, "network": False},
            "machine": machine(),
            "before_version": subprocess.check_output([str(args.before.resolve()), "version"], text=True).strip(),
            "after_version": subprocess.check_output([str(args.after.resolve()), "version"], text=True).strip(),
            "reference": inputs[1], "policy_sha256": inputs[3],
            "legacy_result_equal": True, "profiled_result_equal": True,
            "expected_exit_code": 0 if args.identical else 10, "existing": 2 if args.identical else 1,
            "new": 0 if args.identical else 1, "resolved": 0 if args.identical else 1,
            "rounds": rows,
            "medians_seconds": {key: statistics.median(x["wall_seconds"] for x in data)
                                for key, data in rows.items()},
            "profiled": measured,
            "after_second_pass_under_10s": rows["after"][1]["wall_seconds"] < 10,
            "memory_scope": "sampled peak working set of devdoctor process only, excluding child analyzers"
        }
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(report, indent=2, ensure_ascii=True) + "\n", encoding="utf-8")
    print(json.dumps(report, indent=2, ensure_ascii=True))


if __name__ == "__main__":
    main()
