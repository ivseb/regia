import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

SCRIPTS = Path(__file__).resolve().parent
SHA = "a" * 40


class ReleaseTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.output = self.root / "output"
        self.output.touch()
        self.env = dict(PATH=f"{self.root}:{os.environ['PATH']}", GITHUB_SHA=SHA,
                        GITHUB_REPOSITORY="example/project", GITHUB_REF_NAME="v1.2.3",
                        GITHUB_OUTPUT=str(self.output), GITHUB_STEP_SUMMARY=str(self.root / "summary"),
                        VERSION="1.2.3", SOURCE=SHA, FORCE="false", GITHUB_RUN_ID="1",
                        GITHUB_RUN_ATTEMPT="1")
        self.stub("gh", '''
case "$2" in
  */releases/latest) echo v1.2.3 ;;
  */commits/v1.2.3) echo "$GITHUB_SHA" ;;
  */ci.yml/*) cat ci ;;
  */e2e.yml/*) cat e2e ;;
  *) exit 1 ;;
esac''')
        self.stub("docker", '''
echo "$*" >> calls
case "$1 $2" in
  'image inspect') echo "manifest-$3" ;;
  'image save') tar -cf - -C "${3#regia:}" manifest.json ;;
  'load ') cat >/dev/null ;;
  'buildx imagetools')
    case "$3" in
      create) if [ "$4" = "--metadata-file" ]; then cp metadata "$5"; fi ;;
      inspect) cat index ;;
      *) exit 1 ;;
    esac ;;
  'tag '*|'push '*) ;;
  *) exit 1 ;;
esac''')
        self.stub("zstd", "echo archive")
        self.run_data("ci")
        self.run_data("e2e")
        for arch in ("amd64", "arm64"):
            folder = self.root / f"verified-{arch}"
            folder.mkdir()
            for variant in ("server", "demo"):
                tag = f"{variant}-{arch}"
                digest = hashlib.sha256(tag.encode()).hexdigest()
                (folder / f"{variant}.id").write_text("sha256:" + digest)
                (self.root / tag).mkdir()
                (self.root / tag / "manifest.json").write_text(json.dumps([{"Config": f"blobs/sha256/{digest}"}]))
            (folder / "before").write_text("2")
            (folder / "after").write_text("2")

    def stub(self, name, body):
        path = self.root / name
        path.write_text("#!/usr/bin/env bash\nset -e\n" + body)
        path.chmod(0o700)

    def run_data(self, workflow, **overrides):
        data = dict(head_sha=SHA, head_branch="main", event="push", conclusion="success")
        data.update(overrides)
        (self.root / workflow).write_text(json.dumps({"workflow_runs": [data]}))

    def invoke(self, script, *args, success=True, **changes):
        result = subprocess.run(["bash", SCRIPTS / script, *args], cwd=self.root, env=self.env | changes,
                                capture_output=True, text=True)
        self.assertEqual(result.returncode == 0, success, result.stderr)
        return self.output.read_text()

    def test_release_requires_both_pushes_on_exact_commit(self):
        self.invoke("release-gate.sh")
        self.invoke("release-gate.sh", GITHUB_REF_NAME="v1.2.3-rc", success=False)
        for workflow in ("ci", "e2e"):
            for change in (dict(head_sha="b" * 40), dict(head_branch="other"),
                           dict(event="pull_request"), dict(conclusion=None), dict(conclusion="failure")):
                self.run_data(workflow, **change)
                self.invoke("release-gate.sh", success=False)
            (self.root / workflow).write_text('{"workflow_runs":[]}')
            self.invoke("release-gate.sh", success=False)
            self.run_data(workflow)

    def test_nightly_requires_improvement_and_unchanged_source(self):
        self.assertEqual(self.invoke("nightly.sh", "compare"), "")
        (self.root / "verified-arm64/after").write_text("1")
        self.invoke("nightly.sh", "compare", SOURCE="b" * 40, success=False)
        self.assertEqual(self.invoke("nightly.sh", "compare"), "publish=true\n")

    def test_force_permits_equal_counts_but_never_regression(self):
        (self.root / "verified-amd64/after").write_text("3")
        self.invoke("nightly.sh", "compare", FORCE="true", success=False)
        (self.root / "verified-amd64/after").write_text("2")
        self.assertEqual(self.invoke("nightly.sh", "compare", FORCE="true"), "publish=true\n")

    def test_missing_image_config_stops_promotion(self):
        (self.root / "demo-amd64/manifest.json").write_text('[{}]')
        self.invoke("promote.sh", "stage", success=False)
        self.assertNotIn("push", (self.root / "calls").read_text())

    def test_image_id_mismatch_stops_promotion(self):
        (self.root / "verified-arm64/demo.id").write_text("unexpected")
        self.invoke("promote.sh", "stage", success=False)
        self.assertNotIn("push", (self.root / "calls").read_text())

    def test_stage_checks_platforms_and_never_updates_aliases(self):
        digest = "sha256:" + "1" * 64
        (self.root / "metadata").write_text(json.dumps({"containerimage.descriptor": {"digest": digest}}))
        manifests = []
        for arch in ("amd64", "arm64"):
            manifests.append({"platform": {"os": "linux", "architecture": arch}})
            (self.root / "index").write_text(json.dumps({"manifests": manifests}))
            result = self.invoke("promote.sh", "stage", success=arch == "arm64")
        self.assertEqual(result, f"server={digest}\ndemo={digest}\n")
        self.assertNotIn(":latest", (self.root / "calls").read_text())
        self.invoke("promote.sh", "version", SERVER=digest, DEMO=digest)
        self.assertNotIn(":latest", (self.root / "calls").read_text())
        self.invoke("promote.sh", "aliases", SERVER=digest, DEMO=digest)
        self.assertIn(f":latest ghcr.io/example/project@{digest}", (self.root / "calls").read_text())
