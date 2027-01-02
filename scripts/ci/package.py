"""L'impronta segue l'eseguibile installato anche quando si promuove un pacchetto già firmato."""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess


def fingerprint(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def manifest(folder, sha, version):
    if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9.+-]{0,63}", version):
        raise ValueError("Versione non valida")
    entries = [f"versione={version}", f"commit={sha}"]
    for name in ("regia", "regia-dev", "scripts.tgz"):
        entries.append(f"sha256 {name}={fingerprint(folder / name)}")
    return "\n".join(entries) + "\n"


def describe(folder, sha, version, trial, demo, environment):
    expected = manifest(folder, sha, version)
    if (folder / "MANIFEST").read_text() != expected:
        raise ValueError("Il pacchetto non corrisponde al commit o alle impronte firmate")
    if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9_.-]*", environment) or environment == "demo":
        raise ValueError("Ambiente di prova non valido o uguale alla demo")
    outputs = {"versione": version}
    targets = []
    for key, enabled, binary, target in (
        ("trial", trial, "regia", environment), ("demo", demo, "regia-dev", "demo")
    ):
        digest = "sha256:" + fingerprint(folder / binary)
        outputs[key] = digest
        if enabled:
            targets.append(dict(binary=binary, environment=target, digest=digest))
    outputs["targets"] = json.dumps(targets)
    return outputs


def verify_demo(folder, sha, version, identity):
    expected = {"commit": sha, "version": version, "digest": "sha256:" + fingerprint(folder / "regia-dev")}
    if identity != expected:
        raise ValueError("Il binario della demo è diverso da quello provato dal browser")


if __name__ == "__main__":
    env = os.environ
    folder = Path("pacchetto")
    sha = env["SOURCE_SHA"]
    if subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip() != sha:
        raise SystemExit("Commit diverso da quello verificato")
    if not env["REUSE"]:
        folder.mkdir()
        for name in ("regia", "regia-dev"):
            (Path("bin") / name).rename(folder / name)
        subprocess.run(["tar", "-czf", folder / "scripts.tgz", "scripts"], check=True)
        version = Path("bin/version").read_text().strip()
        (folder / "MANIFEST").write_text(manifest(folder, sha, version))
    else:
        version = (folder / "MANIFEST").read_text().splitlines()[0].removeprefix("versione=")
    values = describe(folder, sha, version, env["TRIAL"] == "si", env["DEMO"] == "si", env["TRIAL_ENV"])
    if env["DEMO"] == "si":
        verify_demo(folder, sha, version, json.loads(Path("browser/regia-dev.json").read_text()))
    with open(env["GITHUB_OUTPUT"], "a") as out:
        for key, value in values.items():
            print(f"{key}={value}", file=out)
