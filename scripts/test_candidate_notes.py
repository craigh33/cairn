import unittest
from unittest.mock import patch

from candidate_notes import changelog


class CandidateNotesTests(unittest.TestCase):
    repo = "craigh33/cairn"
    sha = "0ef84b7c13f607635b1a387cc594440b978172ed"
    prefix = ("## Changelog\n\n- [0ef84b7](https://github.com/craigh33/cairn/commit/"
              "0ef84b7c13f607635b1a387cc594440b978172ed) ")
    link = " ([#30](https://github.com/craigh33/cairn/pull/30))"

    def test_squash(self):
        subject = "feat: default portable configuration to ~/.cairn"
        self.assertEqual(changelog(self.repo, self.sha, subject + " (#30)"),
                         self.prefix + subject + self.link)

    @patch("candidate_notes.subprocess.check_output")
    def test_merge(self, api):
        api.return_value = ('[{"merged_at":"2026-12-13","merge_commit_sha":"' + self.sha +
                            '","number":30,"title":"feat: use .cairn"}]')
        self.assertEqual(changelog(self.repo, self.sha, "Merge pull request #30 from owner/home"),
                         self.prefix + "feat: use .cairn" + self.link)

    @patch("candidate_notes.subprocess.check_output", return_value="[]")
    def test_direct_push(self, _api):
        subject = "fix: handle #42 in `cairn init`"
        self.assertEqual(changelog(self.repo, self.sha, subject), self.prefix + subject)
