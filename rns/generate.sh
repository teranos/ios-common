#!/bin/sh
# 「[Fable 5.2] The Go of proto/rns, made by the protoc-gen-go this module's go.mod names,」
# 「[Fable 5.2] with the Error's definition read from the sacred-error it names.」
set -eu
cd "$(dirname "$0")"
# 「[Fable 5.2] Downloaded first: a module not yet in the cache has no directory to name.」
go mod download github.com/teranos/sacred-error
sacred="$(go list -m -f '{{.Dir}}' github.com/teranos/sacred-error)/proto"
test -f "$sacred/sacred/error/v1/error.proto"
bin="$(mktemp -d)"
trap 'rm -rf "$bin"' EXIT
go build -o "$bin/protoc-gen-go" google.golang.org/protobuf/cmd/protoc-gen-go
protoc -I ../proto -I "$sacred" \
  --plugin="protoc-gen-go=$bin/protoc-gen-go" \
  --go_out=. --go_opt=module=github.com/teranos/ios-common/rns \
  --go_opt='Msacred/error/v1/error.proto=github.com/teranos/ios-common/rns/sacred/error/v1;errorv1' \
  rns/v1/rns.proto sacred/error/v1/error.proto
