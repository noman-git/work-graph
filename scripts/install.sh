#!/bin/sh
# Install or update Work Graph: the work-graph helper and the Herdr mod (macOS and Linux).
#
#   curl -fsSL https://raw.githubusercontent.com/noman-git/work-graph/main/scripts/install.sh | sh
#   scripts/install.sh --from-source     in a clone: build the helper with Go, copy the mod
#
# It never edits your Claude settings, CLAUDE.md or Herdr layouts; it prints those steps.
# Environment:
#   WORK_GRAPH_VERSION       release to install, such as 0.1.0 (default: the latest)
#   WORK_GRAPH_REPO          GitHub repo (default: noman-git/work-graph)
#   WORK_GRAPH_RELEASES_URL  where releases are (default: https://github.com/<repo>/releases)
#   WORK_GRAPH_BIN           folder for the helper (default: ~/.local/bin)
#   HERDR_APP_HOME           Herdr's folder (default: ~/.config/herdr-app)
set -eu

repo=${WORK_GRAPH_REPO:-noman-git/work-graph}
releases=${WORK_GRAPH_RELEASES_URL:-https://github.com/$repo/releases}
bin_dir=${WORK_GRAPH_BIN:-$HOME/.local/bin}
app_home=${HERDR_APP_HOME:-$HOME/.config/herdr-app}
mod_dir=$app_home/mods/work-graph
share=$HOME/.local/share/work-graph

say() { printf 'work-graph: %s\n' "$*"; }
die() { printf 'work-graph: %s\n' "$*" >&2; exit 1; }

from_source=no
for arg in "$@"; do
  case "$arg" in
    --from-source) from_source=yes ;;
    -h | --help) sed -n '2,15s/^# \{0,1\}//p' "$0"; exit 0 ;;
    *) die "unknown option: $arg (see --help)" ;;
  esac
done

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

# Copy a mod folder into place file by file. Herdr reloads a mod when its files change; writing
# over each file keeps the folder there the whole time. Files the new version no longer has go away.
install_mod() {
  src=$1
  mkdir -p "$mod_dir"
  (cd "$src" && find . -type f) | sort > "$tmp/new-files"
  (cd "$mod_dir" && find . -type f ! -name '*.d.ts' ! -name jsconfig.json) | sort | while IFS= read -r f; do
    grep -qxF "$f" "$tmp/new-files" || rm -f "$mod_dir/$f"
  done
  (cd "$src" && find . -type d) | while IFS= read -r d; do mkdir -p "$mod_dir/$d"; done
  while IFS= read -r f; do cat "$src/$f" > "$mod_dir/$f"; done < "$tmp/new-files"
}

# Replace the helper with one rename, so a running gate hook never sees a half-written file.
install_helper() {
  mkdir -p "$bin_dir"
  cp "$1" "$bin_dir/.work-graph.new"
  chmod 755 "$bin_dir/.work-graph.new"
  mv -f "$bin_dir/.work-graph.new" "$bin_dir/work-graph"
}

if [ "$from_source" = yes ]; then
  here=$(cd "$(dirname "$0")/.." && pwd)
  [ -d "$here/helper" ] && [ -d "$here/mods/work-graph" ] || die "--from-source runs in a clone of the work-graph repo"
  command -v go >/dev/null 2>&1 || die "--from-source needs Go 1.24 or later (https://go.dev/dl)"
  version="dev-$(git -C "$here" rev-parse --short HEAD 2>/dev/null || echo local)"
  (cd "$here/helper" && go build -trimpath -ldflags "-X main.version=$version" -o "$tmp/work-graph" .)
  install_helper "$tmp/work-graph"
  mkdir -p "$tmp/mod"
  cp -R "$here/mods/work-graph/." "$tmp/mod/"
  rm -f "$tmp/mod/jsconfig.json" "$tmp/mod"/*.d.ts
  install_mod "$tmp/mod"
  mkdir -p "$share"
  cp -R "$here/claude" "$share/"
else
  command -v curl >/dev/null 2>&1 || die "curl is needed"
  command -v tar >/dev/null 2>&1 || die "tar is needed"
  if command -v sha256sum >/dev/null 2>&1; then sum() { sha256sum "$1" | cut -d' ' -f1; }
  elif command -v shasum >/dev/null 2>&1; then sum() { shasum -a 256 "$1" | cut -d' ' -f1; }
  else die "sha256sum or shasum is needed"; fi

  case "$(uname -s)" in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) die "on Windows, use scripts/install.ps1 in PowerShell" ;;
  esac
  case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *) die "no release is built for $(uname -m); build from source: git clone https://github.com/$repo && work-graph/scripts/install.sh --from-source" ;;
  esac

  version=${WORK_GRAPH_VERSION:-}
  if [ -z "$version" ]; then
    latest=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "$releases/latest") || die "could not reach $releases"
    version=${latest##*/}
  fi
  version=${version#v}
  case "$version" in [0-9]*) ;; *) die "no release found at $releases" ;; esac

  base="$releases/download/v$version"
  helper_file="work-graph_${version}_${os}_${arch}.tar.gz"
  mod_file="work-graph-mod_${version}.tar.gz"
  say "downloading $version for $os/$arch"
  for f in checksums.txt "$helper_file" "$mod_file"; do
    curl -fsSL -o "$tmp/$f" "$base/$f" || die "could not download $base/$f"
  done
  for f in "$helper_file" "$mod_file"; do
    want=$(grep " $f\$" "$tmp/checksums.txt" | cut -d' ' -f1)
    [ -n "$want" ] || die "$f is not in checksums.txt"
    [ "$(sum "$tmp/$f")" = "$want" ] || die "$f does not match its checksum; nothing was installed"
  done

  mkdir -p "$tmp/helper" "$tmp/release"
  tar -xzf "$tmp/$helper_file" -C "$tmp/helper"
  tar -xzf "$tmp/$mod_file" -C "$tmp/release"
  install_helper "$tmp/helper/work-graph"
  install_mod "$tmp/release/mods/work-graph"
  mkdir -p "$share"
  rm -rf "$share/claude"
  cp -R "$tmp/release/claude" "$share/"
fi

say "helper $("$bin_dir/work-graph" version): $bin_dir/work-graph"
say "mod: $mod_dir"
if command -v herdr-app >/dev/null 2>&1; then herdr-app check "$mod_dir" || true
elif [ -x "$HOME/.local/bin/herdr-app" ]; then "$HOME/.local/bin/herdr-app" check "$mod_dir" || true
else say "Herdr is not installed: get it from https://herdr.dev"; fi

if [ ! -e "$HOME/.claude/commands/plan.md" ]; then
  mkdir -p "$HOME/.claude/commands"
  cp "$share/claude/commands/plan.md" "$HOME/.claude/commands/plan.md"
  say "added the /plan command: ~/.claude/commands/plan.md"
elif ! cmp -s "$share/claude/commands/plan.md" "$HOME/.claude/commands/plan.md"; then
  say "~/.claude/commands/plan.md is yours and was left as it is; ours is $share/claude/commands/plan.md"
fi

cat <<EOF

Next steps:
  1. Show it: the command palette, "Work Graph", or a block in a layout:
     { "id": "work-graph", "type": "block", "size": { "px": 420 }, "content": { "mod": "work-graph" } }
  2. Add the plan rules to ~/.claude/CLAUDE.md: $share/claude/plan-workflow.md
  3. Optional, the gate hook in ~/.claude/settings.json ("hooks" > "PreToolUse"):
     { "matcher": "Edit|MultiEdit|Write|NotebookEdit|Bash|Agent",
       "hooks": [{ "type": "command", "command": "$bin_dir/work-graph gate", "timeout": 5 }] }
EOF
case ":$PATH:" in
  *":$bin_dir:"*) ;;
  *) if [ "$bin_dir" = "$HOME/.local/bin" ]; then
       printf '\n%s is not on your PATH; the mod and the gate hook find the helper there anyway.\n' "$bin_dir"
     else
       printf '\n%s is not on your PATH: add it, or the mod does not find the helper.\n' "$bin_dir"
     fi ;;
esac
