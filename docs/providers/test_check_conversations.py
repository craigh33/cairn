"""Negative checks for the two-page, artificial protocol fixture."""

import json
import unittest
from copy import deepcopy

from check_conversations import DECOY, FIXTURES, OMITTED, OMITTED_REPLY, reviewed_prompt


class ReviewedPrompt(unittest.TestCase):
    def setUp(self):
        self.pages = json.loads((FIXTURES / "codex-pages.json").read_text())
        self.selected = self.pages[0]["data"][0]["id"]

    def test_visible_pair(self):
        items = self.pages[0]["data"][0]["items"]
        for kind in ("reasoning", "commandExecution", "system", "hookPrompt", "mcpToolCall", "unknown"):
            items.insert(1, {"type": kind, "text": DECOY})
        items.insert(1, {"type": "agentMessage", "phase": "partial_answer", "text": DECOY})
        prompt = reviewed_prompt(self.pages, self.selected)
        expected = json.loads((FIXTURES / "claude-request.json").read_text())
        self.assertEqual(expected["messages"], [{"role": "user", "content": prompt}])
        for forbidden in (OMITTED, OMITTED_REPLY, DECOY, self.selected):
            self.assertNotIn(forbidden, prompt)

    def test_pagination(self):
        for pages in (self.pages[:1], self.pages + self.pages, self.pages[::-1], [None, self.pages[1]]):
            with self.assertRaises(ValueError):
                reviewed_prompt(pages, self.selected)
        for page in ({"data": []}, {"nextCursor": "next"}, {"data": [{}]}):
            pages = deepcopy(self.pages)
            pages[-1].update(page)
            with self.assertRaises(ValueError):
                reviewed_prompt(pages, self.selected)
        with self.assertRaises(ValueError):
            reviewed_prompt(self.pages, self.pages[1]["data"][0]["id"])
        self.pages[1]["data"][0]["id"] = self.selected
        with self.assertRaises(ValueError):
            reviewed_prompt(self.pages, self.selected)

    def test_turn(self):
        for change in ({"status": "interrupted"}, {"status": "inProgress"}, {"error": {"message": DECOY}},
                       {"itemsView": "summary"}, {"items": [None]}, {"items": [{}] * 17}):
            pages = deepcopy(self.pages)
            pages[0]["data"][0].update(change)
            with self.assertRaises(ValueError):
                reviewed_prompt(pages, self.selected)

    def test_answer(self):
        for change in ({"phase": None}, {"phase": "commentary"}, {"phase": "partial_answer"},
                       {"delivery": "async"}, {"moderation": {"moderated": True}},
                       {"moderation": {"display": "hidden"}}, {"questions": [{}]},
                       {"text": "changed"}, {"text": "x" * 2049}):
            pages = deepcopy(self.pages)
            pages[0]["data"][0]["items"][-1].update(change)
            with self.assertRaises(ValueError):
                reviewed_prompt(pages, self.selected)

    def test_user(self):
        for change in ({"type": "image"}, {"text": DECOY}, {"text_elements": [{}]}):
            pages = deepcopy(self.pages)
            pages[0]["data"][0]["items"][0]["content"][0].update(change)
            with self.assertRaises(ValueError):
                reviewed_prompt(pages, self.selected)
