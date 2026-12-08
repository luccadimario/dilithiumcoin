#!/usr/bin/env bash
# Package the per-platform release binaries in DIST into one download per
# platform, with short names and a quick-start note:
#
#   dilithium-macos-arm64.tar.gz   (macOS, Linux: tar.gz)
#   dilithium-windows-amd64.zip    (Windows: zip)
#
# Names carry no version so .../releases/latest/download/<name> always
# serves the newest bundle; the version is in README.txt and `--version`.
#
# Each extracts to a folder holding dilithium (the node), dilithium-cli,
# dilithium-miner and dilithium-cpu-gpu-miner. The miner starts the node it
# finds beside it, so the folder works as-is. The single per-platform files
# in DIST are left untouched for anyone who wants them separately.
#
# Usage: scripts/make-bundles.sh <dist-dir> <version>
set -euo pipefail

DIST=${1:?usage: make-bundles.sh <dist-dir> <version>}
VERSION=${2:?usage: make-bundles.sh <dist-dir> <version>}
DIST=$(cd "$DIST" && pwd)
STAGE=$(mktemp -d)
trap 'rm -rf "$STAGE"' EXIT

binaries=(dilithium dilithium-cli dilithium-miner dilithium-cpu-gpu-miner)
platforms=(darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64)

for platform in "${platforms[@]}"; do
  IFS=/ read -r goos goarch <<<"$platform"
  label="${goos/darwin/macos}-${goarch}"
  ext=""; [ "$goos" = windows ] && ext=".exe"
  folder="dilithium-${label}"
  dir="$STAGE/$folder"
  mkdir -p "$dir"

  for b in "${binaries[@]}"; do
    src="$DIST/${b}-${goos}-${goarch}${ext}"
    [ -f "$src" ] || { echo "missing $src" >&2; exit 1; }
    cp "$src" "$dir/${b}${ext}"
    chmod 755 "$dir/${b}${ext}"
  done

  run="./"; [ "$goos" = windows ] && run=".\\"
  {
    echo "Dilithium ${VERSION} for ${label}"
    echo
    echo "  dilithium                 the node"
    echo "  dilithium-cli             wallet: create, balance, send"
    echo "  dilithium-cpu-gpu-miner   fast CPU miner, recommended (starts the node in this folder)"
    echo "  dilithium-miner           simple reference CPU miner (much slower)"
    echo
    echo "Quick start (run these inside this folder):"
    echo
    if [ "$goos" = darwin ]; then
      echo "  xattr -dr com.apple.quarantine .    # once: let macOS run the downloaded files"
    fi
    echo "  ${run}dilithium-cli${ext} init                        # new wallet; write down the 24 words"
    echo "  ${run}dilithium-cpu-gpu-miner${ext} --address <your-address> --threads 4"
    echo "  ${run}dilithium-cli${ext} send <address> <amount>     # send DLT"
    echo
    echo "The first run syncs the whole chain, which takes a while."
    echo "Docs: https://dilithiumcoin.com/docs"
  } >"$dir/README.txt"
  [ "$goos" = windows ] && sed -i.bak 's/$/\r/' "$dir/README.txt" && rm -f "$dir/README.txt.bak"

  if [ "$goos" = windows ]; then
    (cd "$STAGE" && rm -f "$DIST/$folder.zip" && zip -qr -X "$DIST/$folder.zip" "$folder")
    echo "built $folder.zip"
  else
    COPYFILE_DISABLE=1 tar --no-xattrs -C "$STAGE" -czf "$DIST/$folder.tar.gz" "$folder"
    echo "built $folder.tar.gz"
  fi
done
