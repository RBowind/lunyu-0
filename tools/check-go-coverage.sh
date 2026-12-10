#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root/services/api"

profile=${COVERAGE_FILE:-coverage.out}
html=${COVERAGE_HTML:-coverage.html}
threshold=${COVERAGE_THRESHOLD:-85}
packages=$(go list ./... | grep -vx 'lunyu/cmd/lunyu-api' | paste -sd, -)

go test -count=1 -covermode=atomic -coverpkg="$packages" -coverprofile="$profile" ./...
go tool cover -html="$profile" -o "$html"

total=$(go tool cover -func="$profile" | awk '/^total:/ {gsub(/%/, "", $3); print $3}')
if ! awk -v total="$total" -v threshold="$threshold" 'BEGIN { exit !(total + 0 >= threshold + 0) }'; then
  printf 'Go statement coverage %s%% is below %s%%\n' "$total" "$threshold" >&2
  exit 1
fi

printf 'Go statement coverage: %s%% (threshold %s%%)\n' "$total" "$threshold"
printf 'Coverage profile: %s\n' "$root/services/api/$profile"
printf 'Coverage report: %s\n' "$root/services/api/$html"
