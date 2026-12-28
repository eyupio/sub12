#!/usr/bin/env bash
# Checks scripts/ci-scope.sh against real commits, one case for each part and
# for the ways a change can hide from it.
set -euo pipefail
script="$(cd "$(dirname "$0")" && pwd)/ci-scope.sh"
cd "$(mktemp -d)"
git init -q -b main . && git config user.name t && git config user.email t@example.com && git config commit.gpgsign false
mkdir -p backend/internal frontend/src docs && echo a >backend/internal/a.go && echo a >frontend/src/a.ts && echo d >docs/d.md && git add . && git commit -qm base

try() { # try "what it is" "the jobs expected" a command that changes files
  local name=$1 want=$2 got; shift 2
  git checkout -qb change main && "$@" && git add -A && git commit -qm change
  git checkout -qB merged main && git merge -q --no-ff -m merge change
  got=$(GITHUB_EVENT_NAME=pull_request bash "$script" | sed -n 's/=true$//p' | xargs)
  git checkout -q main && git branch -qD change
  [ "$got" = "$want" ] || { echo "$name: wanted '$want', got '$got'"; exit 1; }
}
add() { mkdir -p "$(dirname "$1")" && echo x >"$1"; }

try "a document" "" add docs/new.md
try "the handoff" "" add handoff.md
try "a frontend source file" "frontend docker_frontend" add frontend/src/b.ts
try "a frontend test" "frontend" add frontend/src/b.test.ts
try "a frontend test helper" "frontend" add frontend/src/__tests__/helper.ts
try "a backend source file" "backend docker_backend" add backend/internal/b.go
try "a backend test" "backend" add backend/internal/b_test.go
try "the nginx config read by backend tests" "backend frontend docker_frontend" add frontend/nginx.conf
try "robots.txt read by backend tests" "backend frontend docker_frontend" add frontend/public/robots.txt
try "a source file moved into docs" "frontend docker_frontend" git mv frontend/src/a.ts docs/a.md
try "a path nobody named" "backend frontend docker_backend docker_frontend" add new-folder/x
try "the workflow" "backend frontend docker_backend docker_frontend" add .github/workflows/ci.yml
all_on() { [ "$(GITHUB_EVENT_NAME=$1 bash "$script" | grep -c '=true$')" = 4 ] || { echo "$2 must run everything"; exit 1; }; }
all_on pull_request "a commit with no parent"
add docs/more.md && git add -A && git commit -qm more
all_on pull_request "a head that is not a merge commit"
all_on push "the default branch"
echo "ci-scope: all cases pass"
