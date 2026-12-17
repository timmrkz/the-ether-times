#!/bin/sh
# Says, for each program and library we build from source and ship, and
# each checker CI fetches by a pin of its own, the version pinned here and
# the newest release upstream, and whether we are behind.
#
#   scripts/upstream.sh          the whole table
#   scripts/upstream.sh --behind only what is behind, and exit 1 if anything is
#
# Dependabot watches the Go modules and the interface's packages. Nothing
# watches what the build scripts fetch, so this does: .github/workflows/security.yml runs it
# every week and keeps one issue open while anything is behind.
#
# llama.cpp makes about thirty builds a day, so it counts as behind only
# once it is LLAMA_SLACK builds back, about a month. A newer release of
# anything else counts the day it comes out, but a pin is raised only to
# a release a week old, the week Dependabot waits, see
# .github/dependabot.yml: a release hijacked is usually found and pulled
# by then. Node is here too, since
# Dependabot does not move it, and so are golangci-lint and zizmor,
# which make lint runs, and govulncheck and osv-scanner, which
# security.yml runs: Dependabot moves none of them. The CI image carries
# golangci-lint, zizmor and osv-scanner at these versions. rcodesign,
# which signs every published build with the Developer ID, is pinned in
# cmd/ethertimes-release/rcodesign.go by its SHA-256, which nothing else
# watches either.
set -e
LLAMA_SLACK=${LLAMA_SLACK:-900}
behind_only=0
[ "${1:-}" = "--behind" ] && behind_only=1

pinned() { awk -F= -v k="$1" '$1 == k { print $2; exit }' "$2"; }

# The newest tag of a repository that matches a pattern, with what the
# pattern does not cover taken off: release candidates, dev tags and the
# like.
newest() {
	git ls-remote --tags --refs "$1" 2>/dev/null | awk '{ sub("refs/tags/", "", $2); print $2 }' |
		grep -E "$2" | sed -E "s/$3//" | sort -V | tail -1
}

llama=$(pinned LLAMA_VERSION scripts/build-llama.sh)
node=$(cat .node-version)
sherpa=$(awk '/k2-fsa\/sherpa-onnx-go(\/v[0-9]+)? /{ print $2; exit }' go.mod | sed 's/^v//')
made() { awk -v k="$1" '$1 == k && $2 == ":=" { print $3; exit }' Makefile; }
golangci=$(made GOLANGCI_LINT_VERSION)
zizmor=$(made ZIZMOR_VERSION)
govulncheck=$(sed -n 's/.*govulncheck@v\([0-9.]*\).*/\1/p' .github/workflows/security.yml | head -1)
osv=$(sed -n 's/.*osv-scanner-\([0-9.]*\)\/osv-scanner$/\1/p' .github/workflows/security.yml | head -1)
rcodesign=$(sed -n 's/^const rcodesignVersion = "\([0-9.]*\)"$/\1/p' cmd/ethertimes-release/rcodesign.go)

out=""
any=0
row() {
	name=$1 have=$2 want=$3 late=$4
	if [ -z "$want" ]; then
		state="upstream did not answer"
	elif [ "$late" = 1 ]; then
		state="behind"
		any=1
	else
		state="current"
	fi
	if [ "$behind_only" = 0 ] || [ "$state" != current ]; then
		out="$out$(printf '| %-13s | %-9s | %-9s | %-23s |' "$name" "$have" "$want" "$state")
"
	fi
}
later() { [ "$1" != "$2" ] && [ "$(printf '%s\n%s\n' "$1" "$2" | sort -V | tail -1)" = "$2" ]; }
check() {
	if [ -n "$3" ] && later "$2" "$3"; then row "$1" "$2" "$3" 1; else row "$1" "$2" "$3" 0; fi
}

check sherpa "$sherpa" "$(newest https://github.com/k2-fsa/sherpa-onnx '^v[0-9]+(\.[0-9]+)+$' '^v')"
# Node within its major, the long-term support line the interface is
# built on. A new major is a choice of its own, not a fix to catch up on.
check node "$node" "$(newest https://github.com/nodejs/node "^v${node%%.*}\\.[0-9]+\\.[0-9]+\$" '^v')"
check golangci-lint "$golangci" "$(newest https://github.com/golangci/golangci-lint '^v[0-9]+(\.[0-9]+)+$' '^v')"
check zizmor "$zizmor" "$(newest https://github.com/zizmorcore/zizmor '^v[0-9]+(\.[0-9]+)+$' '^v')"
check govulncheck "$govulncheck" "$(newest https://github.com/golang/vuln '^v[0-9]+(\.[0-9]+)+$' '^v')"
check osv-scanner "$osv" "$(newest https://github.com/google/osv-scanner '^v[0-9]+(\.[0-9]+)+$' '^v')"
check rcodesign "$rcodesign" "$(newest https://github.com/indygreg/apple-platform-rs '^apple-codesign/[0-9]+(\.[0-9]+)+$' '^apple-codesign.')"
latest=$(newest https://github.com/ggml-org/llama.cpp '^b[0-9]+$' '^b')
if [ -n "$latest" ] && [ "$((latest - ${llama#b}))" -ge "$LLAMA_SLACK" ]; then
	row llama.cpp "$llama" "b$latest" 1
else
	row llama.cpp "$llama" "${latest:+b$latest}" 0
fi

if [ -n "$out" ]; then
	printf '| %-13s | %-9s | %-9s | %-23s |\n' what pinned newest ""
	printf '| %-13s | %-9s | %-9s | %-23s |\n' ------------- --------- --------- -----------------------
	printf '%s' "$out"
fi
if [ "$behind_only" = 1 ] && [ "$any" = 1 ]; then
	exit 1
fi
exit 0
