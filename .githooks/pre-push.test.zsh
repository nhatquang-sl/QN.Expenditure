#!/bin/zsh
# Tests for .githooks/pre-push. Run: .githooks/pre-push.test.zsh
# Each case builds a throwaway repo and feeds the hook what Git passes on a push:
# arguments <remote name> <remote url>, and stdin lines "<local ref> <local sha> <remote ref> <remote sha>".
set -uo pipefail

HOOK="${0:A:h}/pre-push"
ZERO=0000000000000000000000000000000000000000
pass=0; failures=0

check() {
  local label="$1" ok="$2"
  if [[ "$ok" == true ]]; then ((pass++)); print "ok   $label"; else ((failures++)); print "FAIL $label"; fi
}

setup_repo() {
  WORK=$(mktemp -d)
  git -C "$WORK" init -q -b main
  git -C "$WORK" config user.email test@example.com
  git -C "$WORK" config user.name test
  mkdir -p "$WORK/src/WebUI.React/src" "$WORK/golang"
  echo a > "$WORK/src/WebUI.React/src/a.ts"; echo b > "$WORK/golang/b.go"
  git -C "$WORK" add -A && git -C "$WORK" commit -q -m base
  git init -q --bare "$WORK.remote.git"
  git -C "$WORK" remote add origin "$WORK.remote.git"
  git -C "$WORK" push -q origin main
  BASE=$(git -C "$WORK" rev-parse HEAD)
  MARK="$WORK.ran"
}

commit_change() {  # commit_change <path>
  echo "$RANDOM" >> "$WORK/$1"; git -C "$WORK" add -A; git -C "$WORK" commit -q -m "change $1"
  git -C "$WORK" rev-parse HEAD
}

run_hook() {  # run_hook <stdin> <visual command> [cwd]
  local cwd="${3:-$WORK}"
  OUT=$(cd "$cwd" && print -r -- "$1" | PRE_PUSH_VISUAL_CMD="$2" "$HOOK" origin "$WORK.remote.git" 2>&1); CODE=$?
}

RECORD='touch "$PRE_PUSH_MARK"'
export PRE_PUSH_MARK

# 1. A frontend change runs the visual tests, and a pass lets the push through.
setup_repo; PRE_PUSH_MARK=$MARK
sha=$(commit_change src/WebUI.React/src/a.ts)
run_hook "refs/heads/main $sha refs/heads/main $BASE" "$RECORD"
check "frontend change runs visual tests and passes" "$([[ $CODE == 0 && -f $MARK ]] && echo true)"

# 2. A failing visual run cancels the push and explains how to accept an intended change.
setup_repo; PRE_PUSH_MARK=$MARK
sha=$(commit_change src/WebUI.React/src/a.ts)
run_hook "refs/heads/main $sha refs/heads/main $BASE" 'exit 1'
check "failing visual tests cancel the push" "$([[ $CODE != 0 ]] && echo true)"
check "failure message names the update command" "$([[ $OUT == *"test-visual -- --update"* ]] && echo true)"
check "failure message says where the diff images are" "$([[ $OUT == *".vitest/attachments"* ]] && echo true)"

# 3. A change outside the frontend skips the visual tests.
setup_repo; PRE_PUSH_MARK=$MARK
sha=$(commit_change golang/b.go)
run_hook "refs/heads/main $sha refs/heads/main $BASE" "$RECORD"
check "non-frontend change skips visual tests" "$([[ $CODE == 0 && ! -f $MARK && $OUT == *skip* ]] && echo true)"

# 4. A new branch with a frontend commit runs the visual tests.
setup_repo; PRE_PUSH_MARK=$MARK
git -C "$WORK" switch -q -c feature
sha=$(commit_change src/WebUI.React/src/a.ts)
run_hook "refs/heads/feature $sha refs/heads/feature $ZERO" "$RECORD"
check "new branch with frontend commit runs visual tests" "$([[ $CODE == 0 && -f $MARK ]] && echo true)"

# 5. A new branch with only non-frontend commits skips them.
setup_repo; PRE_PUSH_MARK=$MARK
git -C "$WORK" switch -q -c feature
sha=$(commit_change golang/b.go)
run_hook "refs/heads/feature $sha refs/heads/feature $ZERO" "$RECORD"
check "new branch without frontend commits skips visual tests" "$([[ $CODE == 0 && ! -f $MARK ]] && echo true)"

# 6. Deleting a remote branch has nothing to test.
setup_repo; PRE_PUSH_MARK=$MARK
run_hook "(delete) $ZERO refs/heads/old $BASE" "$RECORD"
check "branch deletion passes without running visual tests" "$([[ $CODE == 0 && ! -f $MARK ]] && echo true)"

# 7. The hook works when git push is run from a subfolder.
setup_repo; PRE_PUSH_MARK=$MARK
sha=$(commit_change src/WebUI.React/src/a.ts)
run_hook "refs/heads/main $sha refs/heads/main $BASE" "$RECORD" "$WORK/golang"
check "runs correctly from a subfolder" "$([[ $CODE == 0 && -f $MARK ]] && echo true)"

# 8. Nothing to push.
setup_repo; PRE_PUSH_MARK=$MARK
run_hook "" "$RECORD"
check "empty input passes without running visual tests" "$([[ $CODE == 0 && ! -f $MARK ]] && echo true)"

print "\n$pass passed, $failures failed"
(( failures == 0 ))
