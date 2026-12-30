"""Synthetic release fixtures for the Homebrew handoff. Never contact GitHub."""

import hashlib
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import brew_formula as brew


class ReleaseTests(unittest.TestCase):
    commit = "a" * 40
    candidate = "v0.1.0-rc.5"

    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.output = Path(directory.name)
        self.private = True
        self.make_release(self.candidate)
        self.api = patch("brew_formula.api", side_effect=self.get)
        self.api.start()
        self.addCleanup(self.api.stop)

    def make_release(self, tag):
        self.release = {
            "id": 100, "tag_name": tag, "target_commitish": self.commit, "draft": False,
            "prerelease": "-rc." in tag, "assets": [],
        }
        self.files = {}

        def attach(name, body):
            number = len(self.files) + 1
            self.files[f"/releases/assets/{number}"] = body
            digest = hashlib.sha256(body).hexdigest()
            self.release["assets"].append({
                "name": name, "state": "uploaded", "id": number, "digest": "sha256:" + digest,
            })
            return digest

        lines = []
        for system, ext in (("linux", "tar.gz"), ("darwin", "tar.gz"), ("windows", "zip")):
            for arch in ("amd64", "arm64"):
                name = f"cairn_{tag[1:]}_{system}_{arch}.{ext}"
                lines.append(f"{attach(name, name.encode())}  {name}\n")
        attach("checksums.txt", "".join(lines).encode())

    def get(self, path="", *, binary=False):
        if binary:
            return self.files[path]
        if path.startswith("/git/ref/"):
            return {"object": {"sha": self.commit, "type": "commit"}}
        if path.startswith("/releases/tags/"):
            return self.release
        self.assertEqual(path, "")
        return {"private": self.private}

    def run_generator(self, tag=None):
        return brew.generate(tag or self.candidate, self.commit, self.output, 100)

    def test_private_candidate_and_channel_isolation(self):
        path = self.run_generator()
        self.assertEqual(path.name, "cairn-rc.rb")
        content = path.read_text()
        self.assertIn('from v0.1.0-rc.5 release', content)
        self.assertIn('conflicts_with "cairn"', content)
        self.assertEqual(content.count("using: ReleaseDownloadStrategy"), 4)
        self.assertNotIn("windows", content)
        for asset in self.release["assets"][:4]:
            self.assertIn(asset["name"], content)
            self.assertIn(asset["digest"].split(":")[1], content)
        self.assertEqual(self.run_generator().read_text(), content)
        self.private = False
        self.make_release("v0.1.0")
        stable = self.run_generator("v0.1.0")
        self.assertEqual(stable.name, "cairn.rb")
        self.assertNotIn("ReleaseDownloadStrategy", stable.read_text())
        self.assertIn('conflicts_with "cairn-rc"', stable.read_text())
        self.assertEqual(path.read_text(), content)

    def test_reject_draft_wrong_channel_wrong_id_or_wrong_commit(self):
        for field, bad in [("draft", True), ("prerelease", False), ("id", 43),
                           ("tag_name", "v0.1.0"), ("target_commitish", "b" * 40)]:
            with self.subTest(field=field), patch.dict(self.release, {field: bad}):
                with self.assertRaises(ValueError):
                    self.run_generator()
        with self.assertRaises(ValueError):
            brew.generate(self.candidate, "b" * 40, self.output)

    def test_stale_and_retagged_release(self):
        self.make_release("v0.1.0-rc.10")
        path = self.run_generator("v0.1.0-rc.10")
        original = path.read_bytes()
        self.make_release(self.candidate)
        with self.assertRaises(ValueError):
            self.run_generator()
        self.assertEqual(path.read_bytes(), original)
        self.make_release("v0.1.0-rc.10")
        self.release["id"] = 101
        with self.assertRaises(ValueError):
            brew.generate("v0.1.0-rc.10", self.commit, self.output, 101)

    def test_invalid_version(self):
        for tag in ("v0.1", "v1.0.0-rc.01", "v1.0.0-rc", "v1.0.0\n", "v01.2.3", "v0.1.2-dev"):
            with self.subTest(tag=tag), self.assertRaises(ValueError):
                self.run_generator(tag)

    def test_mismatched_manifest_asset_and_missing_file(self):
        with patch.dict(self.files, {"/releases/assets/1": b"changed"}), self.assertRaises(ValueError):
            self.run_generator()
        assets = self.release["assets"]
        with patch.dict(assets[0], {"digest": "sha256:" + "0" * 64}), self.assertRaises(ValueError):
            self.run_generator()
        with patch.dict(assets[0], {"state": "open"}), self.assertRaises(ValueError):
            self.run_generator()
        assets.pop()
        with self.assertRaises(ValueError):
            self.run_generator()
        self.assertFalse((self.output / "Formula").exists())

    @patch("brew_formula.subprocess.run")
    def test_no_access(self, run):
        run.return_value.returncode = 1
        with self.assertRaisesRegex(ValueError, "authentication"):
            self.api.stop()
            self.run_generator()
