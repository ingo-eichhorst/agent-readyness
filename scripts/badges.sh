#!/bin/bash
# The coverage badge and the ARS badge in README.md. The workflow "Update Badges" runs this.
#
#   scripts/badges.sh measure            run the tests and ARS, print the URLs of both badges
#   scripts/badges.sh write <file>       put the URLs from that output into README.md
#   scripts/badges.sh coverage <profile> print the total of a coverage profile, such as 84.8

set -euo pipefail

fail() {
  echo "badges.sh: $*" >&2
  exit 1
}

# The names of functions stand in the same output, and some contain "total". So only the
# first column tells which line has the total.
coverage() {
  local total
  total=$(go tool cover -func="$1" | awk '$1 == "total:" { sub(/%$/, "", $NF); print $NF }')
  [[ $total =~ ^[0-9]+(\.[0-9]+)?$ ]] || fail "no single total in the coverage profile $1: '$total'"
  echo "$total"
}

coverage_color() {
  awk -v percent="$1" 'BEGIN {
    print (percent >= 80 ? "brightgreen" : percent >= 60 ? "green" : percent >= 40 ? "yellow" : "red")
  }'
}

measure() {
  local percent color ars_url
  go test ./... -coverprofile=cover.out >&2
  percent=$(coverage cover.out)
  color=$(coverage_color "$percent")
  ars_url=$(go run ./cmd/ars scan . --json --badge --no-llm | jq -er .badge_url)
  echo "https://img.shields.io/badge/coverage-${percent}%25-${color}"
  echo "$ars_url"
}

# write_badge replaces the URL of the badge that begins with $1 by $2.
write_badge() {
  local count
  count=$(grep -cF "]($1" README.md || true)
  [[ $count == 1 ]] || fail "README.md has $count badges that begin with $1, want 1"
  URL=$2 PREFIX="]($1" awk '
    (start = index($0, ENVIRON["PREFIX"])) {
      rest = substr($0, start + 2)
      $0 = substr($0, 1, start + 1) ENVIRON["URL"] substr(rest, index(rest, ")"))
    }
    { print }
  ' README.md > README.md.new
  cat README.md.new > README.md
  rm README.md.new
}

write() {
  local name prefix url
  for name in coverage ARS; do
    prefix="https://img.shields.io/badge/$name-"
    url=$(grep -F "$prefix" "$1") || fail "$1 has no URL for the $name badge"
    [[ $url =~ ^https://img\.shields\.io/badge/[A-Za-z0-9._%-]+$ ]] || fail "unexpected URL for the $name badge: $url"
    write_badge "$prefix" "$url"
  done
}

case "${1:-} $#" in
  "measure 1") measure ;;
  "write 2") write "$2" ;;
  "coverage 2") coverage "$2" ;;
  *) fail "usage: badges.sh measure | write <file> | coverage <profile>" ;;
esac
