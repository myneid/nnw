#!/bin/sh
set -eu
cd "$(dirname "$0")"
out=${1:-dist/packages}
mkdir -p "$out"
for platform in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64; do
  dir="$out/nnw-portable-$platform"
  mkdir -p "$dir"
  GOOS=${platform%-*} GOARCH=${platform#*-} CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags="-s -w" -o "$dir/nnw-portable" .
  cp README.md "$dir/README.md"
  COPYFILE_DISABLE=1 tar -C "$dir" -czf "$dir.tar.gz" nnw-portable README.md
done
cd "$out"
if command -v sha256sum >/dev/null; then
  sha256sum nnw-portable-*.tar.gz > SHA256SUMS
else
  shasum -a 256 nnw-portable-*.tar.gz > SHA256SUMS
fi
