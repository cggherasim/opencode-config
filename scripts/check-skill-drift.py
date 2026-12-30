#!/usr/bin/env python3
"""Check whether installed upstream skills have drifted from recorded overrides."""

from __future__ import annotations

import argparse
import hashlib
import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
MANIFEST_PATH = ROOT / "opencode" / "skill-overrides" / "manifest.json"
OVERRIDES_DIR = ROOT / "opencode" / "skills"
DEFAULT_UPSTREAM_DIR = Path.home() / ".agents" / "skills"
IGNORED_NAMES = {"__pycache__", ".DS_Store"}
IGNORED_SUFFIXES = {".pyc", ".pyo"}


def iter_files(directory: Path):
    for path in sorted(directory.rglob("*")):
        if not path.is_file():
            continue
        relative = path.relative_to(directory).as_posix()
        if any(part in IGNORED_NAMES for part in relative.split("/")):
            continue
        if path.suffix in IGNORED_SUFFIXES:
            continue
        yield relative, path


def hash_files(directory: Path) -> dict[str, str]:
    return {
        relative: hashlib.sha256(path.read_bytes()).hexdigest()
        for relative, path in iter_files(directory)
    }


def compare(expected: dict[str, str], actual: dict[str, str]):
    missing = sorted(set(expected) - set(actual))
    added = sorted(set(actual) - set(expected))
    changed = sorted(
        name for name in set(expected) & set(actual) if expected[name] != actual[name]
    )
    return missing, added, changed


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--upstream-dir",
        type=Path,
        default=DEFAULT_UPSTREAM_DIR,
        help=f"Directory containing installed upstream skills (default: {DEFAULT_UPSTREAM_DIR})",
    )
    parser.add_argument(
        "--record",
        action="store_true",
        help="Replace snapshot hashes in manifest.json with hashes from --upstream-dir",
    )
    parser.add_argument(
        "--quiet",
        action="store_true",
        help="Suppress the success message",
    )
    args = parser.parse_args()

    if not MANIFEST_PATH.exists():
        print(f"ERROR: manifest not found: {MANIFEST_PATH}", file=sys.stderr)
        return 1

    manifest = json.loads(MANIFEST_PATH.read_text())
    skills = manifest.get("skills", {})
    if not isinstance(skills, dict) or not skills:
        print("ERROR: manifest has no skills entries", file=sys.stderr)
        return 1

    override_names = {
        path.name
        for path in OVERRIDES_DIR.iterdir()
        if path.is_dir() and not path.name.startswith(".")
    }
    manifest_names = set(skills)
    if override_names != manifest_names:
        missing_entries = sorted(override_names - manifest_names)
        missing_overrides = sorted(manifest_names - override_names)
        if missing_entries:
            print(
                "ERROR: override directories missing from manifest: "
                + ", ".join(missing_entries),
                file=sys.stderr,
            )
        if missing_overrides:
            print(
                "ERROR: manifest entries missing override directories: "
                + ", ".join(missing_overrides),
                file=sys.stderr,
            )
        return 1

    actual_by_name: dict[str, dict[str, str]] = {}
    for name in sorted(skills):
        upstream = args.upstream_dir / name
        if not upstream.is_dir():
            print(f"ERROR: upstream skill directory not found: {upstream}", file=sys.stderr)
            return 1
        actual_by_name[name] = hash_files(upstream)

    if args.record:
        for name in sorted(skills):
            skills[name]["snapshotFiles"] = actual_by_name[name]
            print(f"recorded {name} ({len(actual_by_name[name])} files)")
        MANIFEST_PATH.write_text(json.dumps(manifest, indent=2) + "\n")
        return 0

    drift_count = 0
    for name in sorted(skills):
        expected = skills[name].get("snapshotFiles", {})
        actual = actual_by_name[name]
        missing, added, changed = compare(expected, actual)
        if not (missing or added or changed):
            continue
        drift_count += 1
        print(f"DRIFT: {name}")
        for label, items in (
            ("missing from upstream", missing),
            ("added upstream", added),
            ("changed upstream", changed),
        ):
            for item in items:
                print(f"  {label}: {item}")

    if drift_count:
        print(
            f"\n{drift_count} skill(s) differ from the recorded upstream snapshot. "
            "Review and refresh the override, then run this script with --record."
        )
        return 1

    if not args.quiet:
        print(f"No skill drift detected across {len(skills)} overrides.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
