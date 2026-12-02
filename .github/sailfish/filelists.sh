#!/usr/bin/env bash
# filelists.sh - checks that the sailfish branch compiles the same files as
# its base for every target without the sailfish tag: the fork must not
# change what a build of any other platform contains. Only exp/textinput's
# hoststate.go and hoststate_test.go are new on every target; they hold the
# host-driven driver's seed logic, which tests exercise on every platform.
#
#   .github/sailfish/filelists.sh <base tag, e.g. v2.10.5>
set -euo pipefail

base=$1
top=$(git rev-parse --show-toplevel)
tmp=$(mktemp -d)
trap 'git -C "$top" worktree remove --force "$tmp/base" >/dev/null 2>&1 || true; rm -rf "$tmp"' EXIT
git -C "$top" worktree add --detach "$tmp/base" "$base" >/dev/null 2>&1

list() { # dir goos goarch
	(cd "$1" && CGO_ENABLED=0 GOOS=$2 GOARCH=$3 GOFLAGS=-mod=mod go list -e -test \
		-f '{{$d := .ImportPath}}{{range .GoFiles}}{{$d}} {{.}}{{"\n"}}{{end}}{{range .TestGoFiles}}{{$d}} {{.}}{{"\n"}}{{end}}' ./... |
		grep -v '^$' | grep -v '^[^ ]*\.test ' | sed 's/ \[.*//' | sort -u)
}

status=0
for target in linux/amd64 linux/arm64 darwin/arm64 windows/amd64; do
	goos=${target%/*} goarch=${target#*/}
	list "$tmp/base" "$goos" "$goarch" >"$tmp/base.txt"
	list "$top" "$goos" "$goarch" | grep -v '^github.com/hajimehoshi/ebiten/v2/exp/textinput hoststate\(_test\)\?\.go$' >"$tmp/head.txt"
	if diff -u "$tmp/base.txt" "$tmp/head.txt" >"$tmp/diff.txt"; then
		echo "$target: same $(wc -l <"$tmp/head.txt" | tr -d ' ') files as $base"
	else
		echo "$target: files differ from $base:"
		cat "$tmp/diff.txt"
		status=1
	fi
done
exit $status
