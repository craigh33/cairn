"""Check scenario selection without running clients or sending requests."""

from functools import partial
import unittest
from unittest.mock import patch

import check_recall


class RecallTests(unittest.TestCase):
    def test_modes(self):
        directions = [("claude", "codex"), ("codex", "claude")]
        preferences = [("preferences", *pair) for pair in directions]
        default = [("portable_startup",), ("discovery",), *preferences, ("native_topic",), ("vault_recall",)]
        for pair in directions:
            default.extend([("exercise", *pair), ("handoff", *pair)])
        modes = {
            "": default,
            "--discovery-only": [("discovery",)],
            "--portable-only": [("portable_startup",)],
            "--preferences-only": preferences,
            "--modules-only": [("module_startup",)],
            "--branches-only": [("branch_reminder", "claude"), ("branch_reminder", "codex")],
        }
        names = {case[0] for cases in modes.values() for case in cases}
        args = ["--cairn", __file__, "--claude", __file__, "--codex", __file__]
        for mode, expected in modes.items():
            with self.subTest(mode=mode):
                calls, homes = [], []

                def record(name, options, *params):
                    home = params[-1]
                    self.assertTrue(home.is_dir())
                    self.assertNotIn(home, homes)
                    homes.append(home)
                    calls.append((name, *params[:-1]))

                with patch.multiple(check_recall, **{name: partial(record, name) for name in names}):
                    check_recall.main(args + ([mode] if mode else []))
                self.assertEqual(calls, expected)
                self.assertFalse(any(home.exists() for home in homes))
