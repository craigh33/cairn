"""Exercise the actual planner against local Git history with no GitHub access."""

import json
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest

from candidate import MANIFEST, next_version

ROOT = Path(__file__).resolve().parents[1]


class CandidateTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.repo = Path(temp.name)
        self.git("init", "-q")
        self.git("config", "user.name", "Test")
        self.git("config", "user.email", "test@example.invalid")
        self.manifest("0.0.0")
        shutil.copy(ROOT / "release-please-config.json", self.repo)
        self.commit("chore: bootstrap")
        (self.repo / "scripts").mkdir()
        shutil.copy(ROOT / "scripts/candidate.py", self.repo / "scripts")
        self.commit("ci: publish candidates")

    def git(self, *args):
        return subprocess.check_output(["git", *args], cwd=self.repo, text=True).strip()

    def manifest(self, version):
        (self.repo / MANIFEST).write_text(json.dumps({".": version}))

    def commit(self, message):
        self.git("add", ".")
        self.git("commit", "--allow-empty", "-qm", message)
        return self.git("rev-parse", "HEAD")

    def check(self, tag, channel="candidate"):
        result = subprocess.check_output(
            [sys.executable, "scripts/candidate.py"], cwd=self.repo, text=True)
        self.assertEqual(result, f"channel={channel}\ntag={tag}\n")

    def test_out_of_order_and_retry(self):
        first = self.git("rev-parse", "HEAD")
        second = self.commit("docs: explain candidates")
        self.check("v0.1.0-rc.2")
        self.git("tag", "v0.1.0-rc.2")
        self.git("checkout", "-q", first)
        self.check("v0.1.0-rc.1")
        self.git("checkout", "-q", second)
        self.check("v0.1.0-rc.2")
        self.commit("fix: failed checks leave a gap")
        self.commit("fix: restore build")
        self.check("v0.1.0-rc.4")

    def test_stable_resets_numbering_and_ignores_existing_tags(self):
        self.git("tag", "v0.1.0-rc.1")
        self.manifest("0.1.0")
        self.commit("chore(main): release 0.1.0")
        self.check("v0.1.0", "stable")
        self.git("tag", "v0.1.0")
        self.commit("feat(cli): add a command")
        self.check("v0.2.0-rc.1")
        self.git("tag", "v0.2.0-rc.1")
        self.commit("fix: update help")
        self.check("v0.2.0-rc.2")

    def test_version_targets(self):
        for message, expected in [
            ("docs: more examples", "1.1.1"),
            ("fix: check path", "1.1.1"),
            ("feat(cli): add flag", "1.2.0"),
            ("fix!: change CLI", "2.0.0"),
            ("feat: change\n\nBREAKING CHANGE: new ABI", "2.0.0"),
            ("chore: promote\n\nRelease-As: 1.4.0", "1.4.0"),
        ]:
            with self.subTest(message=message):
                self.assertEqual(next_version("1.1.0", message, "0.1.0"), expected)

    def retry(self, tag):
        script = Path(__file__).with_name("verify_retry.py").resolve()
        return subprocess.run([sys.executable, script, tag], cwd=self.repo, text=True,
                              capture_output=True, timeout=15)

    def test_recovery(self):
        target = self.git("rev-parse", "HEAD")
        self.git("tag", "v0.1.0-rc.1")
        self.commit("fix: repair the workflow")
        self.assertEqual(self.retry("v0.1.0-rc.1").stdout.strip(), target)
        self.git("tag", "v0.1.0")
        for bad in ["v0.1.0", "HEAD", "v0.1.0-rc.1^", "v0.1.0-rc.2", "--help"]:
            with self.subTest(bad=bad):
                self.assertNotEqual(self.retry(bad).returncode, 0)
        self.git("checkout", "-qb", "side")
        self.commit("feat: unpublished change")
        self.git("tag", "v0.1.0-rc.3")
        self.git("checkout", "-q", "-")
        self.git("merge", "--no-ff", "-qm", "merge side branch", "side")
        self.assertNotEqual(self.retry("v0.1.0-rc.3").returncode, 0)
