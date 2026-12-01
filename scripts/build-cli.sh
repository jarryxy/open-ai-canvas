#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
output="${1:-$root/.local/cache/cli-release}"
version="${YINGCE_CLI_VERSION:-$(cat "$root/VERSION")}"
[[ "$version" =~ ^v?[0-9]+(\.[0-9]+){2,3}(-[a-zA-Z0-9.-]+)?$ ]] || { echo 'Invalid CLI release version' >&2; exit 1; }
mkdir -p "$output"
output="$(cd "$output" && pwd)"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
release="$output/releases/$version"
mkdir -p "$release"

for target in darwin/arm64 darwin/amd64 linux/arm64 linux/amd64 windows/amd64; do
    system="${target%/*}"
    architecture="${target#*/}"
    package="$work/yingce-$version-$system-$architecture"
    mkdir -p "$package/skills"
    binary=yingce
    if [ "$system" = windows ]; then binary=yingce.exe; fi
    (cd "$root/cli" && CGO_ENABLED=0 GOOS="$system" GOARCH="$architecture" go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$package/$binary" ./cmd/yingce)
    cp -R "$root/skills/yingce-canvas" "$root/skills/yingce-drama" "$package/skills/"
    cp "$root/scripts/install-cli.py" "$package/install-cli.py"
    python3 - "$package" "$version" <<'PY'
import hashlib, json, pathlib, sys
root = pathlib.Path(sys.argv[1])
(root / 'manifest.json').write_text(json.dumps({'name': 'yingce-cli', 'version': sys.argv[2], 'contractVersion': 'external-authoring/1', 'skills': ['yingce-canvas', 'yingce-drama']}, ensure_ascii=False, indent=2) + '\n')
files = sorted(p for p in root.rglob('*') if p.is_file() and p.name != 'SHA256SUMS')
(root / 'SHA256SUMS').write_text(''.join(hashlib.sha256(p.read_bytes()).hexdigest() + '  ' + p.relative_to(root).as_posix() + '\n' for p in files))
PY
    if [ "$system" = windows ]; then
        python3 - "$package" "$release" <<'PY'
import pathlib, sys, zipfile
root = pathlib.Path(sys.argv[1])
with zipfile.ZipFile(pathlib.Path(sys.argv[2]) / (root.name + '.zip'), 'w', zipfile.ZIP_DEFLATED) as archive:
    for path in sorted(root.rglob('*')):
        if path.is_file():
            archive.write(path, path.relative_to(root.parent))
PY
    else
        COPYFILE_DISABLE=1 tar -czf "$release/$(basename "$package").tar.gz" -C "$work" "$(basename "$package")"
    fi
done
python3 - "$output" "$version" "$root/scripts" <<'PY'
import hashlib, json, pathlib, sys
root = pathlib.Path(sys.argv[1])
version = sys.argv[2]
release = root / 'releases' / version
packages = []
for target in ['darwin-arm64', 'darwin-amd64', 'linux-arm64', 'linux-amd64', 'windows-amd64']:
    path = release / f'yingce-{version}-{target}{".zip" if target.startswith("windows") else ".tar.gz"}'
    packages.append({'platform': target, 'file': path.name, 'url': f'/cli/releases/{version}/{path.name}', 'sha256': hashlib.sha256(path.read_bytes()).hexdigest(), 'size': path.stat().st_size})
(release / 'SHA256SUMS').write_text(''.join(p['sha256'] + '  ' + p['file'] + '\n' for p in packages))
manifest = json.dumps({'name': 'yingce-cli', 'version': version, 'contractVersion': 'external-authoring/1', 'skills': ['yingce-canvas','yingce-drama'], 'packages': packages}, ensure_ascii=False, indent=2) + '\n'
(release / 'manifest.json').write_text(manifest)
(root / 'releases' / 'manifest.json').write_text(manifest)
for suffix in ['sh', 'ps1', 'bat']:
    script = (pathlib.Path(sys.argv[3]) / f'install-cli.{suffix}').read_text().replace('__YINGCE_VERSION__', version)
    (root / f'install.{suffix}').write_text(script)
PY
echo "CLI packages: $output"
