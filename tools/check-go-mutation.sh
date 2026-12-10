#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root/services/api"

if [ -n "${GITHUB_BASE_REF:-}" ]; then
  git fetch origin "$GITHUB_BASE_REF"
  diff_ref="origin/$GITHUB_BASE_REF"
elif [ -n "${MUTATION_DIFF:-}" ]; then
  diff_ref=$MUTATION_DIFF
else
  diff_ref="HEAD^"
fi

if ! git rev-parse --verify "$diff_ref" >/dev/null 2>&1; then
  printf 'Mutation diff base %s not found; fetch full history first\n' "$diff_ref" >&2
  exit 1
fi

before=$(git -C "$root" status --porcelain=v1 | git hash-object --stdin)
if [ -n "${GREMLINS:-}" ]; then
  gremlins=$GREMLINS
elif command -v gremlins >/dev/null 2>&1; then
  gremlins=gremlins
else
  gremlins="go run github.com/go-gremlins/gremlins/cmd/gremlins@v0.7.0"
fi
mutation_status=0

run_mutation() {
  path=$1
  run_status=0
  output=$(
    $gremlins unleash --diff "$diff_ref" --threshold-efficacy 70 --threshold-mcover 60 \
      --workers 2 --timeout-coefficient 5 "$path" 2>&1
  ) || run_status=$?
  printf '%s\n' "$output"
  if [ "$run_status" -ne 0 ] &&
    printf '%s\n' "$output" | grep -Fq 'Killed: 0, Lived: 0, Not covered: 0' &&
    printf '%s\n' "$output" | grep -Fq 'Timed out: 0, Not viable: 0'; then
    printf 'No mutants in diff for %s; treated as no-op\n' "$path"
    run_status=0
  fi
  if [ "$run_status" -ne 0 ]; then
    mutation_status=1
  fi
}

printf 'Mutation testing ./internal/domain/... against %s\n' "$diff_ref"
run_mutation ./internal/domain/...

printf 'Mutation testing ./internal/app/... against %s\n' "$diff_ref"
run_mutation ./internal/app/...

after=$(git -C "$root" status --porcelain=v1 | git hash-object --stdin)
if [ "$before" != "$after" ]; then
  printf 'Mutation testing left changes in the working tree\n' >&2
  git -C "$root" status --porcelain=v1 >&2
  exit 1
fi

if [ -z "$(git -C "$root" status --porcelain=v1)" ]; then
  git -C "$root" diff --exit-code
fi

exit "$mutation_status"
