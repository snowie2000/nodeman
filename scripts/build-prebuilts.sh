#!/usr/bin/env bash
set -euo pipefail

targets=("linux/amd64" "linux/arm64" "windows/amd64")
for t in "${targets[@]}"; do
  os=${t%%/*}
  arch=${t##*/}
  dir="prebuilt/${os}-${arch}"
  mkdir -p "$dir"
  out="$dir/nodeman-proxy"
  if [ "$os" = "windows" ]; then out="$out.exe"; fi
  echo "Building $os/$arch -> $out"
  GOOS=$os GOARCH=$arch go build -o "$out" ./cmd/nodeman-proxy
done
