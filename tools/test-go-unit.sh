#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root/services/api"

packages=$(go list ./... | grep -vx 'lunyu/internal/adapter/postgres' | grep -vx 'lunyu/internal/integration')
go test -count=1 $packages
