"""Verify GoReleaser output on the Linux amd64 build runner."""

import argparse
import hashlib
import json
import subprocess
import tarfile
import tempfile
import zipfile
from pathlib import Path

DIST = Path("dist")


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def check_cli(binary, tag):
    with tempfile.TemporaryDirectory() as home:
        executable = Path(home) / "cairn"
        executable.write_bytes(binary)
        executable.chmod(0o700)

        def run(*args):
            return subprocess.run(
                [executable, *args], env={"HOME": home}, cwd=home,
                check=True, text=True, stdout=subprocess.PIPE, timeout=30,
            ).stdout.strip()

        require(run("--version") == f"cairn {tag}", "Wrong embedded version")
        run("init")
        require((Path(home) / ".cairn/cairn.json").is_file(), "Missing portable manifest")
        require((Path(home) / ".local/state/cairn/cairn.sqlite").is_file(), "Missing private database")
        run("memory", "add", "--project", "demo", "Seed the database before integration tests.")
        results = run("memory", "search", "--project", "demo", "seed")
        require("Seed the database" in results, "Quick start search failed")


def check_contents(archive, system, arch, tag):
    if system == "windows":
        with zipfile.ZipFile(archive) as package:
            require(package.testzip() is None, f"Corrupt ZIP in {archive}")
            require(package.getinfo("cairn.exe").file_size > 0, f"Empty executable in {archive}")
            guide = package.read("README.md")
            licence = package.read("LICENSE")
    else:
        with tarfile.open(archive) as package:
            member = package.getmember("cairn")
            require(member.isfile() and member.size and member.mode & 0o111,
                    f"Missing executable in {archive}")
            guide = package.extractfile("README.md").read()
            licence = package.extractfile("LICENSE").read()
            if (system, arch) == ("linux", "amd64"):
                check_cli(package.extractfile(member).read(), tag)
    require(guide == Path("docs/releases/README.md").read_bytes(), f"Wrong guide in {archive}")
    require(licence == Path("LICENSE").read_bytes(), f"Wrong licence in {archive}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("tag", nargs="?", help="expected release tag, omit for a snapshot")
    args = parser.parse_args()
    metadata = json.loads((DIST / "metadata.json").read_text())
    version = metadata["version"]
    tag = metadata["tag"]
    if args.tag is not None:
        require(args.tag == tag == f"v{version}", "Unexpected release tag or version")

    targets = {
        f"cairn_{version}_{system}_{arch}.{suffix}": (system, arch)
        for system, suffix in (("linux", "tar.gz"), ("darwin", "tar.gz"), ("windows", "zip"))
        for arch in ("amd64", "arm64")
    }
    archives = {p.name for p in DIST.iterdir() if p.name.endswith((".zip", ".tar.gz"))}
    require(archives == targets.keys(), f"Unexpected archive set: {archives ^ targets.keys()}")
    lines = (DIST / "checksums.txt").read_text().splitlines()
    require(len(lines) == len(targets), "Unexpected checksum count")
    for name, (system, arch) in targets.items():
        archive = DIST / name
        digest = hashlib.sha256(archive.read_bytes()).hexdigest()
        require(f"{digest}  {name}" in lines, f"Missing or wrong SHA-256 for {name}")
        check_contents(archive, system, arch, tag)
        print(f"Verified {name}")


if __name__ == "__main__":
    main()
