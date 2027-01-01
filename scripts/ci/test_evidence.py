import json
from pathlib import Path
import subprocess
import tempfile
import unittest


class EvidenceTest(unittest.TestCase):
    def setUp(self):
        self.build = dict(commit="a" * 40, version="1.0", digest="sha256:" + "1" * 64)
        self.run_data = dict(head_sha=self.build["commit"], conclusion="success", head_branch="main",
                             event="push", name="e2e", html_url="https://example.test/1",
                             updated_at="2026-01-01T10:00:00Z")

    def render(self, build, run, success):
        with tempfile.TemporaryDirectory() as folder:
            identity = Path(folder) / "regia-dev.json"
            identity.write_text(json.dumps(build))
            args = ["jq", "-e", "--slurpfile", "identity", identity]
            for key, value in dict(sha=self.build["commit"], version=self.build["version"],
                                   digest=self.build["digest"], kind="test", service="example").items():
                args.extend(["--arg", key, value])
            result = subprocess.run([*args, "-f", Path(__file__).with_name("evidence.jq")],
                                    input=json.dumps(run), text=True, capture_output=True)
            self.assertEqual(result.returncode, 0 if success else 4, result.stderr)
            if success:
                return json.loads(result.stdout)
            self.assertEqual(result.stdout, "")

    def test_exact_identity(self):
        record = self.render(self.build, self.run_data, True)
        for key in ("version", "digest", "commit"):
            self.assertEqual(record["source_" + key], self.build[key])
        self.assertEqual(record["reference"], self.run_data["html_url"])

    def test_other_binary_or_run_is_not_evidence(self):
        for key in self.build:
            self.render(self.build | {key: "different"}, self.run_data, False)
        for key in ("head_sha", "conclusion", "head_branch", "event"):
            self.render(self.build, self.run_data | {key: "different"}, False)
