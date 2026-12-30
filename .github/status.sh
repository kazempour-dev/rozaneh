#!/usr/bin/env bash
# Writes the result of a workflow to the branch ci-status, where it can be read
# with git alone. Usage: status.sh NAME RESULT [file]
set -euo pipefail

name=$1 result=$2 details=${3:-}
folder=$(mktemp -d)
git config user.name "$(git log -1 --format=%an)"
git config user.email "$(git log -1 --format=%ae)"
commit=$(git rev-parse HEAD)
for _ in 1 2 3 4 5; do
	rm -rf "$folder"
	git worktree prune
	if git fetch -q origin ci-status 2>/dev/null; then
		git worktree add -qf --detach "$folder" FETCH_HEAD
	else
		git worktree add -qf --detach "$folder"
		git -C "$folder" checkout -q --orphan "status-$RANDOM"
		git -C "$folder" rm -rqf .
	fi
	{
		echo "$name: $result"
		echo "commit $commit"
		date -u +%FT%TZ
		[[ ! -f $details ]] || cat "$details"
	} >"$folder/$name.txt"
	git -C "$folder" add -A
	git -C "$folder" commit -qm "$name: $result"
	if git -C "$folder" push -q origin HEAD:refs/heads/ci-status; then exit 0; fi
	sleep $((RANDOM % 10))
done
exit 1
