#!/usr/bin/env python3
"""Install a verified, unpacked yingce CLI package into user-selected directories."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import tempfile


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--package', type=Path, default=Path(__file__).resolve().parent)
    parser.add_argument('--bin-dir', type=Path, default=Path.home() / '.local' / 'bin')
    parser.add_argument('--skills-dir', type=Path, default=Path.home() / '.agents' / 'skills')
    args = parser.parse_args()
    source = args.package.resolve()
    manifest = json.loads((source / 'manifest.json').read_text())
    if manifest.get('name') != 'yingce-cli' or manifest.get('contractVersion') != 'external-authoring/1':
        raise SystemExit('Unsupported package manifest')
    verified = set()
    for line in (source / 'SHA256SUMS').read_text().splitlines():
        expected, name = line.split('  ', 1)
        candidate = source / name
        item = candidate.resolve()
        if source not in item.parents or candidate.is_symlink() or any(p.is_symlink() for p in candidate.parents if p != source) or not item.is_file():
            raise SystemExit('Invalid checksum path')
        if hashlib.sha256(item.read_bytes()).hexdigest() != expected:
            raise SystemExit('Checksum mismatch: ' + name)
        verified.add(name)
    binary = 'yingce.exe' if os.name == 'nt' else 'yingce'
    targets = [(source / binary, args.bin_dir.expanduser() / binary)]
    for name in manifest['skills']:
        if name not in ('yingce-canvas', 'yingce-drama'):
            raise SystemExit('Unsupported skill name')
        targets.append((source / 'skills' / name, args.skills_dir.expanduser() / name))
    for item, target in targets:
        files = item.rglob('*') if item.is_dir() else [item]
        if any(p.is_file() and p.relative_to(source).as_posix() not in verified for p in files):
            raise SystemExit('Unverified package file')
        if target.exists() and target.is_dir() and not (target / '.yingce-managed.json').is_file():
            raise SystemExit('Refusing to overwrite unmanaged skill: ' + str(target))
        if target.is_symlink():
            raise SystemExit('Refusing to replace symlink: ' + str(target))
    completed = []
    staging = []
    try:
        for item, target in targets:
            target.parent.mkdir(parents=True, exist_ok=True)
            temporary = Path(tempfile.mkdtemp(prefix='.yingce-install-', dir=target.parent))
            staging.append(temporary)
            replacement = temporary / target.name
            if item.is_dir():
                shutil.copytree(item, replacement)
                (replacement / '.yingce-managed.json').write_text(json.dumps(manifest) + '\n')
            else:
                shutil.copy2(item, replacement)
                replacement.chmod(0o755)
            backup = temporary / 'previous'
            if target.exists():
                os.replace(target, backup)
            completed.append((target, backup))
            os.replace(replacement, target)
    except BaseException:
        for target, backup in reversed(completed):
            if target.is_dir():
                shutil.rmtree(target)
            elif target.exists():
                target.unlink()
            if backup.exists():
                os.replace(backup, target)
        raise
    finally:
        for directory in staging:
            shutil.rmtree(directory, ignore_errors=True)
    print(json.dumps({'installed': str(args.bin_dir / binary), 'skills': str(args.skills_dir), 'version': manifest['version']}, ensure_ascii=False))


if __name__ == '__main__':
    main()
