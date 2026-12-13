"""Plan a tag from the checked-out main commit, independent of other CI runs."""

import json
import re
import subprocess
from pathlib import Path

MANIFEST = ".release-please-manifest.json"
VERSION = r"(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)"


def git(*args):
    return subprocess.check_output(["git", *args], text=True).strip()


def next_version(stable, messages, initial):
    override = re.search(r"^Release-As:\s*(" + VERSION + r")\s*$", messages, re.M | re.I)
    if override:
        return override[1]
    if stable == "0.0.0":
        return initial
    major, minor, patch = map(int, stable.split("."))
    breaking = re.search(r"^(?:\w+(?:\([^)]+\))?!:|BREAKING[ -]CHANGE:)", messages, re.M)
    feature = re.search(r"^feat(?:ure)?(?:\([^)]+\))?:", messages, re.M | re.I)
    if breaking and major:
        return f"{major + 1}.0.0"
    if breaking or feature:
        return f"{major}.{minor + 1}.0"
    return f"{major}.{minor}.{patch + 1}"


def plan():
    stable = json.loads(Path(MANIFEST).read_text())["."]
    initial = json.loads(Path("release-please-config.json").read_text())["packages"]["."]["initial-version"]
    if not all(re.fullmatch(VERSION, value) for value in (stable, initial)):
        raise ValueError("Release Please must manage stable versions only")
    baseline = git("log", "--first-parent", "-1", "--format=%H", "--", MANIFEST)
    if baseline == git("rev-parse", "HEAD") and stable != "0.0.0":
        return "stable", f"v{stable}"

    # Bootstrap numbering at the commit that introduced this workflow.
    if stable == "0.0.0":
        first = git("log", "--first-parent", "--diff-filter=A", "--format=%H",
                    "--", "scripts/candidate.py").splitlines()[-1]
        baseline = first + "^"
    commits = f"{baseline}..HEAD"
    count = int(git("rev-list", "--first-parent", "--count", commits))
    messages = git("log", "--first-parent", "--format=%B", commits)
    version = next_version(stable, messages, initial)
    return "candidate", f"v{version}-rc.{count}"


if __name__ == "__main__":
    channel, tag = plan()
    print(f"channel={channel}")
    print(f"tag={tag}")
