#!/usr/bin/env bash
set -euo pipefail

# Release packaging replaces this value; never fetch an unrelated latest release.
version='__YINGCE_VERSION__'
server=''
bin_dir="${YINGCE_BIN_DIR:-$HOME/.local/bin}"
skills_dir="${YINGCE_SKILLS_DIR:-$HOME/.agents/skills}"
while [ "$#" -gt 0 ]; do
    case "$1" in
        --server) server="${2:?--server requires an origin}"; shift 2 ;;
        *) echo "Unknown argument: $1" >&2; exit 1 ;;
    esac
done
server="${server%/}"
[[ "$server" =~ ^(https://([a-zA-Z0-9.-]+|\[[0-9a-fA-F:]+\])(:[0-9]+)?|http://(localhost|127\.0\.0\.1|\[::1\])(:[0-9]+)?)$ ]] || { echo 'Use --server https://your-site (HTTP is only allowed on loopback).' >&2; exit 1; }
case "$(uname -s)" in Darwin) system=darwin ;; Linux) system=linux ;; *) echo 'Unsupported operating system' >&2; exit 1 ;; esac
case "$(uname -m)" in arm64|aarch64) architecture=arm64 ;; x86_64|amd64) architecture=amd64 ;; *) echo 'Unsupported architecture' >&2; exit 1 ;; esac
command -v curl >/dev/null
command -v tar >/dev/null
hash_file() { if command -v sha256sum >/dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi; }
temp=$(mktemp -d)
bin_stage=''; skill_stage=''; changed=0; success=0
cleanup() {
    if [ "$changed" = 1 ] && [ "$success" = 0 ]; then
        rm -f "$bin_dir/yingce"
        [ ! -f "$bin_stage/previous" ] || mv "$bin_stage/previous" "$bin_dir/yingce"
        for skill in yingce-canvas yingce-drama; do
            if [ -f "$skill_stage/$skill.changed" ]; then
                rm -rf "$skills_dir/$skill"
                [ ! -d "$skill_stage/$skill.previous" ] || mv "$skill_stage/$skill.previous" "$skills_dir/$skill"
            fi
        done
    fi
    rm -rf "$temp"
    [ -z "$bin_stage" ] || rm -rf "$bin_stage"
    [ -z "$skill_stage" ] || rm -rf "$skill_stage"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
name="yingce-$version-$system-$architecture"
base="$server/cli/releases/$version"
curl -fsSL --retry 2 "$base/SHA256SUMS" -o "$temp/SHA256SUMS"
curl -fsSL --retry 2 "$base/$name.tar.gz" -o "$temp/package.tar.gz"
expected=$(awk -v file="$name.tar.gz" '$2 == file {print $1}' "$temp/SHA256SUMS")
actual=$(hash_file "$temp/package.tar.gz"); actual=${actual%% *}
[[ "$expected" =~ ^[a-f0-9]{64}$ ]] && [ "$actual" = "$expected" ] || { echo 'Package checksum mismatch' >&2; exit 1; }
tar -xzf "$temp/package.tar.gz" -C "$temp"
package="$temp/$name"
test -f "$package/yingce"
for skill in yingce-canvas yingce-drama; do
    test -f "$package/skills/$skill/SKILL.md"
    if [ -L "$skills_dir/$skill" ] || { [ -e "$skills_dir/$skill" ] && [ ! -f "$skills_dir/$skill/.yingce-managed.json" ]; }; then
        echo "Refusing to overwrite unmanaged Skill: $skills_dir/$skill" >&2; exit 1
    fi
done
mkdir -p "$bin_dir" "$skills_dir"
bin_stage=$(mktemp -d "$bin_dir/.yingce-install.XXXXXX")
skill_stage=$(mktemp -d "$skills_dir/.yingce-install.XXXXXX")
cp "$package/yingce" "$bin_stage/yingce"; chmod 755 "$bin_stage/yingce"
for skill in yingce-canvas yingce-drama; do
    cp -R "$package/skills/$skill" "$skill_stage/$skill"
    printf '{"version":"%s"}\n' "$version" > "$skill_stage/$skill/.yingce-managed.json"
done
[ ! -e "$bin_dir/yingce" ] || cp -p "$bin_dir/yingce" "$bin_stage/previous"
changed=1
mv -f "$bin_stage/yingce" "$bin_dir/yingce"
for skill in yingce-canvas yingce-drama; do
    # Record replacement only after the original directory is safely backed up.
    [ ! -d "$skills_dir/$skill" ] || mv "$skills_dir/$skill" "$skill_stage/$skill.previous"
    touch "$skill_stage/$skill.changed"
    mv "$skill_stage/$skill" "$skills_dir/$skill"
done
"$bin_dir/yingce" version --json
success=1
local_flag=''
[[ "$server" != http://* ]] || local_flag=' --allow-local-http'
printf '\nInstalled CLI: %s/yingce\nSkills: %s\nAdd %s to PATH if needed.\nNext: yingce auth login --server %s%s\n' "$bin_dir" "$skills_dir" "$bin_dir" "$server" "$local_flag"
