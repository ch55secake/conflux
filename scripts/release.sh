#!/usr/bin/env bash
set -euo pipefail

version=${RELEASE_TAG#v}
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
stage=${1:?expected build, package or verify}
case "$stage" in
  build|package|verify) ;;
  *) exit 2 ;;
esac

for os in darwin linux; do
  for arch in amd64 arm64; do
    work="bin/$os-$arch"
    archive="dist/conflux_${version}_${os}_${arch}.tar.gz"
    case "$stage" in
      build)
        printf '    • target    %s/%s\n' "$os" "$arch"
        CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false \
          -ldflags "-s -w -X main.version=$version" -o "$work/conflux" .
        ;;
      package)
        printf '    • archive   %s\n' "$archive"
        mkdir -p dist
        # Normalize tar metadata so a draft retry produces the same bytes.
        python3 - "$work/conflux" "$archive" <<'PY'
import gzip
import os
import sys
import tarfile

with open(sys.argv[1], "rb") as binary, open(sys.argv[2], "wb") as output:
    entry = tarfile.TarInfo("conflux")
    entry.size = os.fstat(binary.fileno()).st_size
    entry.mode = 0o755
    with gzip.GzipFile(filename="", fileobj=output, mode="wb", mtime=0) as stream:
        with tarfile.open(fileobj=stream, mode="w|") as archive:
            archive.addfile(entry, binary)
PY
        ;;
      verify)
        test "$(tar -tzf "$archive")" = conflux
        mkdir -p "$work/check"
        tar -xzf "$archive" -C "$work/check"
        binary="$work/check/conflux"
        test -x "$binary"
        metadata=$(go version -m "$binary")
        grep -Fq "GOOS=$os" <<< "$metadata"
        grep -Fq "GOARCH=$arch" <<< "$metadata"
        if [[ "$os/$arch" == "$(go env GOHOSTOS)/$(go env GOHOSTARCH)" ]]; then
          test "$("$binary" --version)" = "conflux $version"
          "$binary" --help > /dev/null
          printf '    • smoke     conflux %s on %s/%s\n' "$version" "$os" "$arch"
        fi
        ;;
    esac
  done
done

case "$stage" in
  package) (cd dist && shasum -a 256 -- *.tar.gz > checksums.txt) ;;
  verify) (cd dist && shasum -a 256 -c checksums.txt | sed 's/^/    /') ;;
esac
