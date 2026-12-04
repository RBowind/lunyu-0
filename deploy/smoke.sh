#!/bin/sh
set -eu

base=${1:-${BASE_URL:-}}
if [ -z "$base" ]; then
  echo "usage: $0 <base-url>" >&2
  exit 2
fi
base=${base%/}

retries=${SMOKE_RETRIES:-3}
timeout=${SMOKE_TIMEOUT:-10}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

fail() {
  echo "FAIL $*" >&2
}

fetch() {
  path=$1
  out=$2
  attempt=1
  while [ "$attempt" -le "$retries" ]; do
    : >"$out"
    code=$(curl -sS -L --max-time "$timeout" -o "$out" -w '%{http_code}' "$base$path" 2>"$tmp/curl.err" || true)
    if [ "$code" = "200" ]; then
      return 0
    fi
    if [ "$attempt" -lt "$retries" ]; then
      sleep 2
    fi
    attempt=$((attempt + 1))
  done
  fail "GET $path status=${code:-000}"
  if [ -s "$out" ]; then
    echo "response: $(head -c 300 "$out")" >&2
  fi
  if [ -s "$tmp/curl.err" ]; then
    echo "curl: $(head -c 300 "$tmp/curl.err")" >&2
  fi
  return 1
}

fetch "/" "$tmp/index.html"
if ! grep -q '<div id="root"></div>' "$tmp/index.html"; then
  fail "GET / body does not contain the app root"
  echo "response: $(head -c 300 "$tmp/index.html")" >&2
  exit 1
fi

fetch "/healthz" "$tmp/healthz.json"
if ! grep -q '"status"[[:space:]]*:[[:space:]]*"ok"' "$tmp/healthz.json"; then
  fail "GET /healthz body is not ok"
  echo "response: $(head -c 300 "$tmp/healthz.json")" >&2
  exit 1
fi

asset=$(grep -oE '(src|href)="/assets/[^"]+"' "$tmp/index.html" | head -n 1 | sed -E 's/^(src|href)="//; s/"$//')
if [ -z "$asset" ]; then
  fail "GET / did not reference a built asset"
  echo "response: $(head -c 300 "$tmp/index.html")" >&2
  exit 1
fi
fetch "$asset" "$tmp/asset"
if [ ! -s "$tmp/asset" ]; then
  fail "GET $asset returned an empty body"
  exit 1
fi

fetch "/api/v1/sages" "$tmp/sages.json"
if ! grep -q '"items"' "$tmp/sages.json"; then
  fail "GET /api/v1/sages body does not contain items"
  echo "response: $(head -c 300 "$tmp/sages.json")" >&2
  exit 1
fi

echo "smoke ok: $base"
