#!/bin/sh
set -eu

base=${1:-${BASE_URL:-}}
user=${2:-${BASIC_AUTH_USER:-}}
pass=${3:-${BASIC_AUTH_PASS:-}}

if [ -z "$base" ]; then
  echo "usage: $0 <base-url> [basic-auth-user] [basic-auth-password]" >&2
  exit 2
fi
base=${base%/}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

fail() {
  echo "FAIL $*" >&2
}

request() {
  path=$1
  out=$2
  auth=$3
  attempt=1
  while [ "$attempt" -le 3 ]; do
    : >"$out"
    if [ "$auth" = "yes" ]; then
      code=$(curl -sS -L --max-time 15 -u "$user:$pass" -o "$out" -w '%{http_code}' "$base$path" 2>"$tmp/curl.err" || true)
    else
      code=$(curl -sS -L --max-time 15 -o "$out" -w '%{http_code}' "$base$path" 2>"$tmp/curl.err" || true)
    fi
    if [ "$code" = "200" ]; then
      return 0
    fi
    [ "$attempt" -lt 3 ] && sleep 3
    attempt=$((attempt + 1))
  done
  fail "GET $path status=${code:-000}"
  [ -s "$out" ] && echo "response: $(head -c 300 "$out")" >&2
  [ -s "$tmp/curl.err" ] && echo "curl: $(head -c 300 "$tmp/curl.err")" >&2
  return 1
}

if [ -z "$user" ] || [ -z "$pass" ]; then
  echo "basic auth credentials are required" >&2
  exit 2
fi

request "/healthz" "$tmp/healthz.json" no
if ! grep -q '"status"[[:space:]]*:[[:space:]]*"ok"' "$tmp/healthz.json"; then
  fail "GET /healthz body is not ok"
  echo "response: $(head -c 300 "$tmp/healthz.json")" >&2
  exit 1
fi

request "/" "$tmp/index.html" yes
if ! grep -q '<div id="root"></div>' "$tmp/index.html"; then
  fail "GET / body does not contain the app root"
  echo "response: $(head -c 300 "$tmp/index.html")" >&2
  exit 1
fi

asset=$(grep -oE '(src|href)="/assets/[^"]+"' "$tmp/index.html" | head -n 1 | sed -E 's/^(src|href)="//; s/"$//')
if [ -z "$asset" ]; then
  fail "GET / did not reference a built asset"
  echo "response: $(head -c 300 "$tmp/index.html")" >&2
  exit 1
fi
request "$asset" "$tmp/asset" yes
if [ ! -s "$tmp/asset" ]; then
  fail "GET $asset returned an empty body"
  exit 1
fi

request "/api/v1/sages" "$tmp/sages.json" yes
if ! grep -q '"items"' "$tmp/sages.json"; then
  fail "GET /api/v1/sages body does not contain items"
  echo "response: $(head -c 300 "$tmp/sages.json")" >&2
  exit 1
fi

echo "smoke ok: $base"
