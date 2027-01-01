"""Ogni gruppo esegue lo stesso binario da internal/itest, dove le prove cercano i sorgenti."""
from collections import Counter
import json
from pathlib import Path
import re
import statistics
import subprocess
import sys
import time
import tempfile

ROOT = Path(__file__).resolve().parents[2]
BIN = ROOT / "bin"
SUITE = BIN / "integration.test"


def distribute(tests, durations, count):
    if count < 1 or len(tests) < count or len(set(tests)) != len(tests):
        raise ValueError("Catalogo delle prove non valido")
    fallback = statistics.median(durations.values()) if durations else 1
    weights = {name: max(0.01, durations.get(name, fallback)) for name in tests}
    groups = [[] for _ in range(count)]
    totals = [0.0] * count
    for name in sorted(tests, key=lambda test: (-weights[test], test)):
        index = totals.index(min(totals))
        groups[index].append(name)
        totals[index] += weights[name]
    if Counter(t for group in groups for t in group) != Counter(tests):
        raise ValueError("Distribuzione incompleta")
    return groups


def prepare(count):
    start = time.monotonic()
    listing = subprocess.check_output([SUITE, "-test.list=^Test"], cwd=ROOT / "internal/itest", text=True)
    tests = [line for line in listing.splitlines() if line.startswith("Test")]
    print(f"Elenco di {len(tests)} prove in {time.monotonic() - start:.2f} s")
    durations = {}
    for data in sorted((BIN / "history").glob("integration-*.json")):
        durations.update(json.loads(data.read_text()))
    groups = distribute(tests, durations, count)
    for index, group in enumerate(groups, 1):
        (BIN / f"group-{index}.json").write_text(json.dumps(group))
        print(f"Gruppo {index}: {len(group)} prove, {len(durations.keys() & set(group))} durate note")


def run(index):
    tests = json.loads((BIN / f"group-{index}.json").read_text())
    pattern = "^(" + "|".join(map(re.escape, tests)) + ")$"
    command = ["go", "tool", "test2json", "-t", str(SUITE),
               "-test.v=test2json", "-test.timeout=30m", "-test.run=" + pattern]
    durations = {}
    started = time.monotonic()
    with tempfile.TemporaryFile(mode="w+") as log, subprocess.Popen(
        command, cwd=ROOT / "internal/itest", stdout=subprocess.PIPE, text=True
    ) as proc:
        for line in proc.stdout:
            event = json.loads(line)
            name = event.get("Test", "")
            if event["Action"] == "output":
                log.write(event["Output"])
            if name and "/" not in name and event["Action"] in ("pass", "fail", "skip"):
                if name in durations:
                    raise RuntimeError("Prova duplicata: " + name)
                durations[name] = event["Elapsed"]
        if proc.wait() or set(durations) != set(tests):
            log.seek(0)
            for line in log:
                print(line, end="")
    (BIN / f"integration-{index}.json").write_text(json.dumps(durations, sort_keys=True))
    print(f"Gruppo {index}: {len(durations)} prove in {time.monotonic() - started:.2f} s")
    if proc.returncode or set(durations) != set(tests):
        raise SystemExit("Prove fallite o mancanti: " + ", ".join(sorted(set(tests) - durations.keys())))


if __name__ == "__main__":
    {"prepare": prepare, "run": run}[sys.argv[1]](int(sys.argv[2]))
