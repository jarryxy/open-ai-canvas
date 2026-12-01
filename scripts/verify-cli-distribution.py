#!/usr/bin/env python3
"""Verify actual HTTP distribution, including SPA/file routing boundaries."""
import hashlib
import json
import sys
import urllib.error
import urllib.request

origin = sys.argv[1].rstrip('/')


def get(path):
    with urllib.request.urlopen(origin + path, timeout=60) as response:
        return response.read()


for page in ['/cli', '/cli/']:
    assert b'<html' in get(page).lower(), page
for name in ['install.sh', 'install.ps1', 'install.bat']:
    content = get('/cli/' + name)
    assert b'<html' not in content.lower() and b'__YINGCE_VERSION__' not in content, name
manifest = json.loads(get('/cli/releases/manifest.json'))
assert len(manifest['packages']) == 5
version = manifest['version']
assert json.loads(get(f'/cli/releases/{version}/manifest.json')) == manifest
checksums = get(f'/cli/releases/{version}/SHA256SUMS').decode()
for package in manifest['packages']:
    body = get(package['url'])
    assert len(body) == package['size']
    assert hashlib.sha256(body).hexdigest() == package['sha256']
    assert f"{package['sha256']}  {package['file']}" in checksums
for path in ['/cli/missing.sh', '/cli/releases/missing.zip']:
    try:
        get(path)
        raise AssertionError(f'{path} must return HTTP 404')
    except urllib.error.HTTPError as error:
        assert error.code == 404
print(f'PASS HTTP CLI distribution {version}: pages, installers, five package hashes, manifest, missing-file 404')
