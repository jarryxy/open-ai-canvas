#!/usr/bin/env python3
"""Exercise the shipped native installer with an isolated HOME and real packages."""
import functools
import hashlib
import http.server
import json
import os
import pathlib
import platform
import shutil
import subprocess
import sys
import tempfile
import threading
import tarfile
import zipfile


def main():
    distribution = pathlib.Path(sys.argv[1]).resolve()
    with tempfile.TemporaryDirectory() as directory:
        root = pathlib.Path(directory)
        shutil.copytree(distribution, root / 'www' / 'cli')
        handler = functools.partial(http.server.SimpleHTTPRequestHandler, directory=str(root / 'www'))
        server = http.server.ThreadingHTTPServer(('127.0.0.1', 0), handler)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        origin = f'http://127.0.0.1:{server.server_port}'
        binary = root / 'bin' / ('yingce.exe' if os.name == 'nt' else 'yingce')
        skills = root / 'skills'
        env = {**os.environ, 'YINGCE_BIN_DIR': str(binary.parent), 'YINGCE_SKILLS_DIR': str(skills)}
        if os.name == 'nt':
            command = ['powershell.exe', '-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', str(root / 'www/cli/install.ps1'), '-Server', origin, '-BinDir', str(binary.parent), '-SkillsDir', str(skills)]
        else:
            command = ['bash', str(root / 'www/cli/install.sh'), '--server', origin]

        def install(success):
            result = subprocess.run(command, env=env, capture_output=True, text=True)
            assert (result.returncode == 0) == success, result.stdout + result.stderr

        try:
            install(True)
            manifest = json.loads((distribution / 'releases/manifest.json').read_text())
            result = subprocess.check_output([str(binary), 'version', '--json'], text=True)
            assert manifest['version'] in result, result
            for skill in ['yingce-canvas', 'yingce-drama']:
                assert (skills / skill / 'SKILL.md').is_file()
            install(True)  # managed upgrade
            original = hashlib.sha256(binary.read_bytes()).hexdigest()
            marker = skills / 'yingce-canvas/.yingce-managed.json'
            marker.unlink()
            install(False)  # protect user-owned Skill
            assert hashlib.sha256(binary.read_bytes()).hexdigest() == original
            marker.write_text('{}')
            system = {'Darwin': 'darwin', 'Linux': 'linux', 'Windows': 'windows'}[platform.system()]
            arch = 'arm64' if platform.machine().lower() in ('arm64', 'aarch64') else 'amd64'
            item = next(p for p in manifest['packages'] if p['platform'] == f'{system}-{arch}')
            archive = root / 'www/cli/releases' / manifest['version'] / item['file']
            original_archive = archive.read_bytes()
            sums = archive.parent / 'SHA256SUMS'
            original_sums = sums.read_text()
            unpack = root / 'broken-package'
            unpack.mkdir()
            if system == 'windows':
                with zipfile.ZipFile(archive) as bundle:
                    bundle.extractall(unpack)
            else:
                with tarfile.open(archive) as bundle:
                    bundle.extractall(unpack)
            package_root = next(p for p in unpack.iterdir() if p.is_dir())
            (package_root / binary.name).write_bytes(b'not an executable\n')
            if system == 'windows':
                with zipfile.ZipFile(archive, 'w') as bundle:
                    for path in package_root.rglob('*'):
                        if path.is_file():
                            bundle.write(path, path.relative_to(unpack))
            else:
                with tarfile.open(archive, 'w:gz') as bundle:
                    bundle.add(package_root, arcname=package_root.name)
            sums.write_text(original_sums.replace(item['sha256'], hashlib.sha256(archive.read_bytes()).hexdigest()))
            install(False)  # a correctly downloaded but unrunnable binary must roll back
            assert hashlib.sha256(binary.read_bytes()).hexdigest() == original
            for skill in ['yingce-canvas', 'yingce-drama']:
                assert (skills / skill / 'SKILL.md').is_file()
            archive.write_bytes(original_archive)
            sums.write_text(original_sums)
            for package in (root / 'www/cli/releases').rglob('yingce-*'):
                if package.is_file():
                    with package.open('ab') as stream:
                        stream.write(b'corrupted')
            install(False)  # hash rejection must preserve previous installation
            assert hashlib.sha256(binary.read_bytes()).hexdigest() == original
            print('PASS native install, packaged version, both Skills, managed upgrade, unmanaged protection, failed replacement rollback, checksum rejection')
        finally:
            server.shutdown()


if __name__ == '__main__':
    main()
