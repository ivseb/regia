import json
from pathlib import Path
import tempfile
import unittest

from e2e_binary import find_build, record
from package import verify_demo


class BrowserBinaryTest(unittest.TestCase):
    def setUp(self):
        self.run = dict(id=14, event="push", head_branch="main", head_sha="abc", status="in_progress")
        self.artifacts = [dict(name="binari-linux-amd64", expired=False)]

    def get(self, endpoint):
        if endpoint.startswith("workflows/ci.yml/runs?"):
            return {"workflow_runs": [self.run]}
        self.assertEqual(endpoint, "runs/14/artifacts?name=binari-linux-amd64")
        return {"artifacts": self.artifacts}

    def test_build_available_before_all_checks_finish(self):
        self.assertEqual(find_build("abc", self.get), 14)
        self.artifacts.clear()
        self.assertIsNone(find_build("abc", self.get))
        self.run["status"] = "completed"
        with self.assertRaises(RuntimeError):
            find_build("abc", self.get)

    def test_untrusted_or_expired_build(self):
        for key in ("event", "head_sha", "head_branch"):
            previous = self.run[key]
            self.run[key] = "other"
            with self.assertRaises(ValueError):
                find_build("abc", self.get)
            self.run[key] = previous
        self.artifacts[0]["expired"] = True
        self.assertIsNone(find_build("abc", self.get))

    def test_only_tested_binary_can_reach_demo(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            (folder / "regia-dev").write_bytes(b"demo")
            (folder / "version").write_text("1.2.3")
            record(folder, "abc")
            identity = json.loads((folder / "identities/regia-dev.json").read_text())
            verify_demo(folder, "abc", "1.2.3", identity)
            for key in ("commit", "version", "digest"):
                with self.assertRaises(ValueError):
                    verify_demo(folder, "abc", "1.2.3", identity | {key: "other"})
            (folder / "regia-dev").write_bytes(b"different")
            with self.assertRaises(ValueError):
                verify_demo(folder, "abc", "1.2.3", identity)
