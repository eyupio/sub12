#!/usr/bin/env bash
# Says which CI jobs a pull request needs, as name=true or name=false.
# Whatever it does not know runs everything; the default branch runs everything.
set -euo pipefail
jobs="backend frontend docker_backend docker_frontend"
everything() { for job in $jobs; do echo "$job=true"; done; exit 0; }

[ "${GITHUB_EVENT_NAME:-}" = pull_request ] || everything # the default branch and the merge queue run it all
git rev-parse -q --verify HEAD^2 >/dev/null || everything # not a merge commit, so HEAD^1 is not the base
files=$(git diff --name-only --no-renames HEAD^1 HEAD) || everything
[ -n "$files" ] || everything

backend=false frontend=false docker_backend=false docker_frontend=false
while IFS= read -r file; do
  case $file in
    # Backend tests read these two frontend files, so a change to either must
    # run both halves. Checked before the frontend folder rules.
    frontend/nginx.conf | frontend/public/robots.txt)
      backend=true frontend=true docker_frontend=true ;;
    frontend/src/*.test.* | frontend/src/*__tests__/*)
      frontend=true ;; # tests do not ship, so no image rebuild
    frontend/*)
      frontend=true docker_frontend=true ;;
    backend/*_test.go)
      backend=true ;; # tests do not ship, so no image rebuild
    backend/*)
      backend=true docker_backend=true ;;
    # Searched: no test, build or image reads these.
    docs/* | README.md | CONTRIBUTING.md | CHANGELOG.md | SECURITY.md | CODE_OF_CONDUCT.md | LICENSE | handoff.md | e2e/* | landing/* | marketing/* | brand/* | .jules/* | .github/ISSUE_TEMPLATE/* | .github/PULL_REQUEST_TEMPLATE.md | .github/CODEOWNERS | .github/copilot-instructions.md) ;;
    *) everything ;; # workflows, scripts, lockfiles at the root, a new folder
  esac
done <<<"$files"
echo "backend=$backend"
echo "frontend=$frontend"
echo "docker_backend=$docker_backend"
echo "docker_frontend=$docker_frontend"
