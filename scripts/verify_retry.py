"""Resolve an existing candidate tag on the checked-out main history."""

import re
import sys

from candidate import VERSION, git


def verify(tag):
    if not re.fullmatch(rf"v{VERSION}-rc\.[1-9][0-9]*", tag, re.ASCII):
        raise ValueError("expected an existing Cairn release candidate tag")
    commit = git("rev-parse", "--verify", f"refs/tags/{tag}^{{commit}}")
    if commit not in git("rev-list", "--first-parent", "HEAD").splitlines():
        raise ValueError("the tag must be on the main first-parent history")
    return commit


if __name__ == "__main__":
    print(verify(sys.argv[1]))
