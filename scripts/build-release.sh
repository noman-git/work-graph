#!/bin/sh
# Build the release files into dist/: the work-graph helper for each platform, the mod with the
# Claude files, and checksums.txt. The release workflow runs this; it runs the same on a Mac.
# Usage: scripts/build-release.sh <version>   (for example 0.1.0 or v0.1.0)
set -eu
version=${1:?usage: scripts/build-release.sh <version>}
version=${version#v}
repo=$(cd "$(dirname "$0")/.." && pwd)
dist="$repo/dist"
# macOS tar would add ._ files for extended attributes.
export COPYFILE_DISABLE=1

rm -rf "$dist"
mkdir -p "$dist"

for target in darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
  os=${target%/*}
  arch=${target#*/}
  name="work-graph_${version}_${os}_${arch}"
  stage="$dist/$name"
  exe=work-graph
  [ "$os" = windows ] && exe=work-graph.exe
  mkdir -p "$stage"
  (cd "$repo/helper" && CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$stage/$exe" .)
  cp "$repo/LICENSE" "$stage/"
  if [ "$os" = windows ]; then
    (cd "$stage" && zip -q -X "$dist/$name.zip" "$exe" LICENSE)
  else
    tar -C "$stage" -czf "$dist/$name.tar.gz" "$exe" LICENSE
  fi
  rm -rf "$stage"
  echo "built $name"
done

name="work-graph-mod_${version}"
stage="$dist/$name"
mkdir -p "$stage/mods"
cp -R "$repo/mods/work-graph" "$stage/mods/"
rm -f "$stage/mods/work-graph/jsconfig.json" "$stage/mods/work-graph"/*.d.ts
sed "s/\"version\": \"[^\"]*\"/\"version\": \"$version\"/" "$repo/mods/work-graph/mod.json" > "$stage/mods/work-graph/mod.json"
cp -R "$repo/claude" "$stage/"
cp "$repo/LICENSE" "$stage/"
tar -C "$stage" -czf "$dist/$name.tar.gz" mods claude LICENSE
rm -rf "$stage"
echo "built $name"

cd "$dist"
if command -v sha256sum >/dev/null 2>&1; then
  sha256sum -- *.tar.gz *.zip > checksums.txt
else
  shasum -a 256 -- *.tar.gz *.zip > checksums.txt
fi
echo "dist: $dist"
