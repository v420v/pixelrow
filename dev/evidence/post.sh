#!/bin/sh
# Puts runs of dev/verify into the one comment of evidence of a pull request, with gh.
#   dev/evidence/post.sh <number of the pull request> <folder of a run>...
# Run it from the root of the repository.
set -eu
[ $# -ge 2 ] || { echo "usage: dev/evidence/post.sh <number of the pull request> <folder of a run>..." >&2; exit 2; }
pr=$1
shift
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
comments="repos/{owner}/{repo}/issues/$pr/comments"
# The comment starts with the marker of main.go.
# Not piped into head, whose status would hide that gh failed, and a second comment would be written.
gh api --paginate "$comments" --jq '.[] | select(.body | startswith("<!-- pixelrow-evidence -->")) | .id' >"$tmp/ids"
id=$(head -n 1 "$tmp/ids")
: >"$tmp/old.md"
if [ -n "$id" ]; then
	gh api "repos/{owner}/{repo}/issues/comments/$id" --jq .body >"$tmp/old.md"
fi
go run ./dev/evidence -pr "$pr" -into "$tmp/old.md" "$@" >"$tmp/new.md"
if [ -n "$id" ]; then
	gh api -X PATCH "repos/{owner}/{repo}/issues/comments/$id" -F "body=@$tmp/new.md" --jq .html_url
else
	gh api "$comments" -F "body=@$tmp/new.md" --jq .html_url
fi
