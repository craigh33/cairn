"""Render the GitHub prerelease changelog for the exact tagged commit."""

import json
import re
import subprocess
import sys


def changelog(repository, sha, subject):
    url = f"https://github.com/{repository}"
    entry = f"- [{sha[:7]}]({url}/commit/{sha})"
    squash = re.search(r" \(#(\d+)\)$", subject)
    if squash:
        number = squash[1]
        subject = subject[:squash.start()]
    else:
        # Custom squash titles and merge commits may omit the PR suffix.
        pulls = json.loads(subprocess.check_output(
            ["gh", "api", f"repos/{repository}/commits/{sha}/pulls"], text=True))
        merged = next((pr for pr in pulls if pr["merged_at"] and pr["merge_commit_sha"] == sha), None)
        if not merged:
            return f"## Changelog\n\n{entry} {subject}"
        number = merged["number"]
        if subject.startswith(f"Merge pull request #{number} "):
            subject = merged["title"]
    return f"## Changelog\n\n{entry} {subject} ([#{number}]({url}/pull/{number}))"


if __name__ == "__main__":
    repo, commit = sys.argv[1:]
    title = subprocess.check_output(["git", "show", "-s", "--format=%s", commit], text=True)
    print(changelog(repo, commit, title.strip()))
