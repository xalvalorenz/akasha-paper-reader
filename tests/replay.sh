#!/bin/bash
# Replay the same eight synthetic fixtures against an explicitly selected clean source tree.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
src=$(cd "${1:-$here/..}" && pwd)
test -f "$src/plan.go" && test -f "$src/plan_test.go" || { echo "请选择含 plan.go 的源码目录"; exit 2; }
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp "$src"/*.go "$src"/go.mod "$work/"
cp -R "$src"/ui "$src"/sample "$work/"
cp "$here"/reproduce130.go.txt "$work"/reproduce_test.go
cd "$work"
export GOWORK=off GOPROXY=off GOTOOLCHAIN=local
go test -count=1 -buildvcs=false -run '^TestSynthetic130Signature$' -v .
