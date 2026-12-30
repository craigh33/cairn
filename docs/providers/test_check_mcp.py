"""Check the stdio fixture's grant and review boundaries without installed clients."""

import json
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import check_mcp


class MemoryToolsTest(unittest.TestCase):
    def setUp(self):
        home = tempfile.TemporaryDirectory()
        self.addCleanup(home.cleanup)
        self.repo = Path(home.name).resolve() / "repo"
        self.repo.mkdir()
        cwd = patch("check_mcp.Path.cwd", return_value=self.repo)
        self.addCleanup(cwd.stop)
        cwd.start()
        command = patch("check_mcp.subprocess.run")
        self.addCleanup(command.stop)
        self.command = command.start()
        self.note = {"source": "claude", "text": "decision"}
        self.command.return_value.stdout = json.dumps({"project": "garden", "notes": [self.note]})

    def test_scope(self):
        for tool, args in [("approve", {}), ("search", {"query": "a", "project": "elsewhere"}),
                           ("search", {"query": " "}), ("propose", {"text": "only"}),
                           ("propose", {"topic": "a", "text": 42})]:
            with self.subTest(tool=tool, args=args), self.assertRaises(check_mcp.Refused):
                check_mcp.call(self.repo, "cairn", tool, args)
        with self.assertRaises(check_mcp.Refused):
            check_mcp.call(self.repo.parent, "cairn", "search", {"query": "a"})
        self.command.assert_not_called()
        self.command.return_value.stdout = json.dumps({"project": "elsewhere", "notes": []})
        with self.assertRaises(check_mcp.Refused):
            check_mcp.call(self.repo, "cairn", "propose", {"topic": "test", "text": "example"})
        self.assertFalse((self.repo.parent / "review.db").exists())

    def test_review(self):
        for topic, text, status in [("Style", "A", "pending"), ("style", "A", "duplicate"),
                                    ("style", "B", "conflict"), ("style", "A", "duplicate")]:
            answer = check_mcp.call(self.repo, "cairn", "propose", {"topic": topic, "text": text})
            self.assertEqual(answer, status)
        self.assertEqual(check_mcp.call(self.repo, "cairn", "search", {"query": "A"}), [self.note])
        self.command.side_effect = subprocess.CalledProcessError(1, "cairn")
        with self.assertRaises(subprocess.CalledProcessError):
            check_mcp.call(self.repo, "cairn", "propose", {"topic": "style", "text": "A"})
        self.assertTrue(all(c.args[0][1:4] == ["agent", "search", "--"] for c in self.command.call_args_list))
