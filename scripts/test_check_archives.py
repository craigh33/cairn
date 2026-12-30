"""Regression checks for the native installation smoke test."""

import os
from pathlib import Path
from shutil import rmtree
from time import sleep
import unittest
from unittest.mock import Mock, patch

from check_archives import check_cli, smoke_home


def sharing_violation():
    error = PermissionError("sharing violation")
    error.winerror = 32
    return error


class SmokeHomeTests(unittest.TestCase):
    def test_transient_unlink(self):
        # Stop at the source removal, before check_cli can launch the installed copy.
        denied = PermissionError("access denied")
        with patch("subprocess.run", return_value=Mock(stdout="cairn dev")) as run, patch("time.sleep"):
            with patch.object(Path, "is_file", return_value=True), patch.object(
                Path, "unlink", side_effect=[sharing_violation(), denied]
            ):
                with self.assertRaises(PermissionError) as caught:
                    check_cli(b"fixture", "dev")
        self.assertIs(caught.exception, denied)
        self.assertEqual([call.args[0][1] for call in run.call_args_list], ["--version", "install", "install"])

    def test_transient_lock_preserves_check_failure(self):
        failures = [sharing_violation(), sharing_violation(), None]
        with patch("shutil.rmtree", side_effect=failures) as cleanup, patch("time.sleep") as wait:
            with self.assertRaisesRegex(SystemExit, "wrong version"), smoke_home() as home:
                self.addCleanup(rmtree, home)
                raise SystemExit("wrong version")
        cleanup.assert_called_with(home)
        self.assertEqual(wait.call_count, 2)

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
        with smoke_home() as home:
            (Path(home) / "cairn.exe").touch()
        self.assertFalse(Path(home).exists())

    @unittest.skipUnless(os.name == "nt", "Windows file sharing")
    def test_installed_executable_open_on_windows(self):
        def release(delay):
            if handle.closed:
                sleep(delay)
            else:
                handle.close()

        with patch("time.sleep", side_effect=release) as wait:
            with smoke_home() as home:
                self.addCleanup(rmtree, home, ignore_errors=True)
                executable = Path(home) / "Programs" / "Cairn" / "cairn.exe"
                executable.parent.mkdir(parents=True)
                handle = executable.open("wb")
                self.addCleanup(handle.close)
        wait.assert_called()
        self.assertFalse(Path(home).exists())
