#!/bin/sh
# Build the work-graph helper and copy the mod into Herdr's mods folder.
# Run again after each change: Herdr reloads a mod when its files change, and it does not
# follow a symlinked mod folder, so the mod is copied, not linked. --inplace: Herdr ignores hidden
# files, and rsync otherwise writes each file to a hidden temp file first.
set -eu
repo=$(cd "$(dirname "$0")/.." && pwd)
bin_dir=${WORK_GRAPH_BIN:-"$HOME/.local/bin"}
mods_dir=${HERDR_MODS:-"$HOME/.config/herdr-app/mods"}

mkdir -p "$bin_dir" "$mods_dir/work-graph"
(cd "$repo/helper" && go build -o "$bin_dir/work-graph" .)
rsync -a --inplace --delete --exclude jsconfig.json --exclude '*.d.ts' "$repo/mods/work-graph/" "$mods_dir/work-graph/"
echo "helper: $bin_dir/work-graph"
echo "mod:    $mods_dir/work-graph"
if command -v herdr-app >/dev/null 2>&1; then herdr-app check "$mods_dir/work-graph"; fi
