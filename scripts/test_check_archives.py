"""Regression checks for the native installation smoke test."""

import os
from pathlib import Path
from shutil import rmtree
import unittest
from unittest.mock import DEFAULT, patch

from check_archives import smoke_home


def sharing_violation():
    error = PermissionError("sharing violation")
    error.winerror = 32
    return error


class SmokeHomeTests(unittest.TestCase):
    def test_transient_lock_preserves_check_failure(self):
        failures = [sharing_violation(), sharing_violation(), DEFAULT]
        with patch("shutil.rmtree", side_effect=failures, wraps=rmtree), patch("time.sleep") as sleep:
            with self.assertRaisesRegex(SystemExit, "wrong version"), smoke_home() as home:
                self.addCleanup(rmtree, home, ignore_errors=True)
                raise SystemExit("wrong version")
        self.assertFalse(Path(home).exists())
        self.assertEqual(sleep.call_count, 2)

    def test_persistent_lock(self):
        locked = sharing_violation()
        with patch("shutil.rmtree", side_effect=locked) as cleanup, patch("time.sleep") as sleep:
            with self.assertRaises(PermissionError) as caught, smoke_home() as home:
                self.addCleanup(rmtree, home)
        self.assertIs(caught.exception, locked)
        self.assertEqual(cleanup.call_count, 6)
        self.assertEqual(sleep.call_count, 5)

    def test_other_permission_error(self):
        denied = PermissionError("access denied")
        with patch("shutil.rmtree", side_effect=denied) as cleanup, patch("time.sleep") as sleep:
            with self.assertRaises(PermissionError) as caught, smoke_home() as home:
                self.addCleanup(rmtree, home)
        self.assertIs(caught.exception, denied)
        cleanup.assert_called_once()
        sleep.assert_not_called()

    def test_normal_cleanup(self):
        with patch("time.sleep") as sleep:
            with smoke_home() as home:
                (Path(home) / "cairn.exe").touch()
        self.assertFalse(Path(home).exists())
        sleep.assert_not_called()

    @unittest.skipUnless(os.name == "nt", "Windows file sharing")
    def test_installed_executable_open_on_windows(self):
        with patch("time.sleep") as sleep:
            with smoke_home() as home:
                self.addCleanup(rmtree, home, ignore_errors=True)
                executable = Path(home) / "Programs" / "Cairn" / "cairn.exe"
                executable.parent.mkdir(parents=True)
                handle = executable.open("wb")
                self.addCleanup(handle.close)
                sleep.side_effect = lambda _: handle.close()
        sleep.assert_called_once()
        self.assertFalse(Path(home).exists())
