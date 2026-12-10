#!/bin/sh
set -eu

# BuildKit supplies TARGETOS/TARGETARCH. Legacy Docker must use the native Go host.
export GOOS="${TARGETOS:-$(go env GOHOSTOS)}"
export GOARCH="${TARGETARCH:-$(go env GOHOSTARCH)}"
printf 'Compiling new-api for %s/%s\n' "$GOOS" "$GOARCH"
go mod download github.com/MoeForge/moejs
moejs_dir=$(go list -m -f '{{.Dir}}' github.com/MoeForge/moejs)
go build -buildvcs=false -pgo="$moejs_dir/default.pgo" \
  -ldflags "-s -w -X 'github.com/QuantumNous/new-api/common.Version=$(cat VERSION)'" \
  -o new-api
