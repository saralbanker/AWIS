"""Inventory original workspaces and check the preserved trial archive."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import stat
import tarfile


def sha(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def inventory(root):
    entries = {}
    roots = sorted(path for path in root.glob("AWIS*") if path.is_dir())
    roots.append(root / "awis-unified-architecture")
    for tree in roots:
        for dirname, dirs, files in os.walk(tree, followlinks=False):
            for path in (Path(dirname), *(Path(dirname, name) for name in files),
                         *(Path(dirname, name) for name in dirs if Path(dirname, name).is_symlink())):
                mode = path.lstat().st_mode
                entry = {"mode": oct(stat.S_IMODE(mode))}
                if stat.S_ISLNK(mode):
                    entry.update(type="link", target=os.readlink(path))
                elif stat.S_ISREG(mode):
                    entry.update(type="file", sha256=sha(path))
                elif stat.S_ISDIR(mode):
                    entry.update(type="dir")
                else:
                    raise ValueError(f"Unexpected file type: {path}")
                entries[str(path.relative_to(root))] = entry
    return entries


def preserved_trial(root):
    packet = root / "awis-unified-architecture"
    archive = packet / "trial-preservation.tar.gz"
    checksum = packet / "evidence-preservation.sha256"
    for line in checksum.read_text().splitlines():
        digest, relative = line.split("  ", 1)
        if sha(root / relative) != digest:
            raise ValueError(f"Original inventory mismatch: {relative}")
    trial = root / "AWIS-productivity-trial/trial"
    files = {}
    with tarfile.open(archive, "r:gz") as preserved:
        members = set()
        for member in preserved:
            relative = Path(member.name)
            if relative.is_absolute() or ".." in relative.parts or relative.parts[0] != "trial":
                raise ValueError(f"Unexpected archive path: {member.name}")
            name = str(Path(*relative.parts[1:]))
            current = trial / name
            if name in members:
                raise ValueError(f"Duplicate archive path: {name}")
            members.add(name)
            if stat.S_IMODE(current.lstat().st_mode) != member.mode:
                raise ValueError(f"Archive mode mismatch: {name}")
            if member.isdir() and current.is_dir():
                continue
            if not member.isfile() or not current.is_file() or current.is_symlink():
                raise ValueError(f"Unexpected archive member type: {name}")
            with preserved.extractfile(member) as stream:
                archive_sha = hashlib.file_digest(stream, "sha256").hexdigest()
            if sha(current) != archive_sha:
                raise ValueError(f"Archive byte mismatch: {name}")
            files[name] = archive_sha
    if members != {".", *(str(path.relative_to(trial)) for path in trial.rglob("*"))}:
        raise ValueError("Original trial and archive path inventories differ")
    expected_copies = {
        "support-triage.requirements.md": ("w1-handwritten", "w1-generated"),
        "invoice-approval.requirements.md": ("w2-handwritten", "w2-generated"),
    }
    frozen_paths = {}
    for line in (trial / "specs/FROZEN_SHA256.txt").read_text().splitlines():
        digest, given = line.split(maxsplit=1)
        name = Path(given).name
        paths = [trial / "specs" / name]
        paths.extend(trial / "workspaces" / arm / "REQUIREMENTS.md" for arm in expected_copies[name])
        for path in paths:
            if sha(path) != digest:
                raise ValueError(f"Frozen requirements mismatch: {path}")
            frozen_paths[str(path.relative_to(trial))] = digest
    if len(frozen_paths) != 6:
        raise ValueError("Expected both frozen requirements and all four workspace copies")
    return {"archive_sha256": sha(archive), "historical_inventory_sha256": sha(checksum),
            "historical_inventory_entries": len(checksum.read_text().splitlines()),
            "archive_files": len(files), "archive_members": len(members), "frozen_requirements": frozen_paths}


def write_json(path, obj):
    path.write_text(json.dumps(obj, sort_keys=True, indent=2) + "\n")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("root", type=Path)
    parser.add_argument("snapshot", type=Path)
    parser.add_argument("--compare", type=Path)
    args = parser.parse_args()
    record = {"workspace": str(args.root.resolve()), "entries": inventory(args.root),
              "preserved_trial": preserved_trial(args.root)}
    write_json(args.snapshot, record)
    print(f"{len(record['entries'])} original path entries and {record['preserved_trial']['archive_files']} archived trial files")
    if args.compare:
        before = json.loads(args.compare.read_text())
        changed = [name for name in sorted(before["entries"].keys() | record["entries"].keys())
                   if before["entries"].get(name) != record["entries"].get(name)]
        same = record == before
        write_json(args.snapshot.with_name("integrity.json"), {
            "identical": same, "changed_paths": changed,
            "original_entries": len(record["entries"]),
            "before_sha256": sha(args.compare), "after_sha256": sha(args.snapshot),
            "preserved_trial": record["preserved_trial"]})
        if not same:
            raise SystemExit(f"Original snapshot differs: {changed}")
