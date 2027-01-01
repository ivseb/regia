import json
from pathlib import Path
import tempfile
import unittest

from package import describe, fingerprint, manifest


class PackageTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.folder = Path(tmp.name)
        for name in ("regia", "regia-dev", "scripts.tgz"):
            (self.folder / name).write_bytes(name.encode())
        (self.folder / "MANIFEST").write_text(manifest(self.folder, "abc", "1.0"))

    def test_environment_follows_binary(self):
        for trial, demo in [(True, True), (False, True), (True, False)]:
            plan = describe(self.folder, "abc", "1.0", trial, demo, "qa")
            targets = json.loads(plan["targets"])
            self.assertEqual(len(targets), int(trial) + int(demo))
            for item in targets:
                is_demo = item["environment"] == "demo"
                name = "regia-dev" if is_demo else "regia"
                self.assertEqual(item["binary"], name)
                self.assertEqual(item["digest"], "sha256:" + fingerprint(self.folder / name))
                self.assertEqual(plan["demo" if is_demo else "trial"], item["digest"])

    def test_wrong_commit_or_changed_binary(self):
        with self.assertRaises(ValueError):
            describe(self.folder, "def", "1.0", True, False, "qa")
        (self.folder / "regia-dev").write_bytes(b"other")
        with self.assertRaises(ValueError):
            describe(self.folder, "abc", "1.0", False, True, "qa")

    def test_deploy_uses_matching_fingerprints(self):
        workflow = (Path(__file__).resolve().parents[2] / ".github/workflows/deploy.yml").read_text()
        declaration = workflow.split("  dichiara:", 1)[1]
        trial, demo = declaration.split("- name: Demo pubblica")
        self.assertIn("REGIA_DIGEST: ${{ needs.pacchetto.outputs.trial }}", trial)
        self.assertIn("REGIA_DIGEST: ${{ needs.pacchetto.outputs.demo }}", demo)
        self.assertIn("scan --file pacchetto/${{ matrix.binary }}", workflow)
        self.assertIn("gate --require-block --digest ${{ matrix.digest }}", workflow)
