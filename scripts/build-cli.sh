#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
output="${1:-$root/.local/cache/cli-release}"
version="${YINGCE_CLI_VERSION:-$(cat "$root/VERSION")}"
mkdir -p "$output"
output="$(cd "$output" && pwd)"

for target in darwin/arm64 darwin/amd64 linux/arm64 linux/amd64 windows/amd64; do
    system="${target%/*}"
    architecture="${target#*/}"
    package="$output/yingce-$version-$system-$architecture"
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
    tar -czf "$package.tar.gz" -C "$output" "$(basename "$package")"
done
python3 - "$output" <<'PY'
import hashlib, pathlib, sys
root = pathlib.Path(sys.argv[1])
(root / 'SHA256SUMS').write_text(''.join(hashlib.sha256(p.read_bytes()).hexdigest() + '  ' + p.name + '\n' for p in sorted(root.glob('*.tar.gz'))))
PY
echo "CLI packages: $output"
