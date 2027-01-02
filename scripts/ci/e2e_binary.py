"""Trova la build del push corrente mentre gli altri controlli CI proseguono."""
import json
import os
from pathlib import Path
import subprocess
import time

from package import fingerprint


def api(endpoint):
    repo = os.environ["GITHUB_REPOSITORY"]
    return json.loads(subprocess.check_output(["gh", "api", f"repos/{repo}/actions/{endpoint}"]))


def find_build(sha, get=api):
    runs = get(f"workflows/ci.yml/runs?event=push&branch=main&head_sha={sha}&per_page=1")["workflow_runs"]
    if not runs:
        return None
    run = runs[0]
    if run["event"] != "push" or run["head_branch"] != "main" or run["head_sha"] != sha:
        raise ValueError("Origine della build diversa dal push richiesto")
    run_id = run["id"]
    artifacts = get(f"runs/{run_id}/artifacts?name=binari-linux-amd64")["artifacts"]
    if any(item["name"] == "binari-linux-amd64" and not item["expired"] for item in artifacts):
        return run_id
    if run["status"] == "completed":
        raise RuntimeError(f"Binari mancanti o scaduti per il giro {run_id}")
    return None


def wait(sha):
    for _ in range(60):
        try:
            run = find_build(sha)
        except subprocess.CalledProcessError:
            run = None
        if run:
            with open(os.environ["GITHUB_OUTPUT"], "a") as out:
                print(f"run={run}", file=out)
            print(f"Uso la build di ci del giro {run} per {sha}")
            return
        time.sleep(20)
    raise RuntimeError("Tempo scaduto in attesa dei binari del push")


def record(folder, sha):
    binary = folder / "regia-dev"
    binary.chmod(0o755)
    identity = {"version": (folder / "version").read_text().strip(),
                "commit": sha, "digest": "sha256:" + fingerprint(binary)}
    dest = folder / "identities"
    dest.mkdir(exist_ok=True)
    (dest / "regia-dev.json").write_text(json.dumps(identity))


if __name__ == "__main__":
    import sys

    if sys.argv[1] == "wait":
        wait(os.environ["GITHUB_SHA"])
    elif sys.argv[1] == "record":
        record(Path("bin"), os.environ["GITHUB_SHA"])
    else:
        raise SystemExit(2)
