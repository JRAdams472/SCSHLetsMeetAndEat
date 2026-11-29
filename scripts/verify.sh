#!/usr/bin/env bash
# Local verification helper for MeetAndEat.
# Runs practical checks that apply to the current state of the repo.
# Safe to run repeatedly; exits non-zero if any check fails.
set -u

cd "$(dirname "$0")/.." || exit 1
fail=0

step() { printf '\n=== %s ===\n' "$1"; }
ok()   { echo "OK: $1"; }
bad()  { echo "FAIL: $1"; fail=1; }
skip() { echo "SKIP: $1"; }

step "Secret scan (tracked files)"
if git ls-files | grep -E '^\.env$|\.local\.json$' | grep -v '.env.example'; then
  bad "secret-looking files are tracked in git"
else
  ok "no .env or *.local.json files tracked"
fi

step "docker compose config"
if command -v docker >/dev/null 2>&1; then
  if SESSION_SECRET=verify-placeholder docker compose config --quiet 2>compose-err.txt; then
    ok "docker compose config valid"
  else
    bad "docker compose config failed: $(cat compose-err.txt)"
  fi
  rm -f compose-err.txt
else
  skip "docker not installed"
fi

step "Backend checks"
if [ -d backend ] && ls backend/*.go backend/go.mod >/dev/null 2>&1 || [ -f backend/go.mod ]; then
  if command -v go >/dev/null 2>&1; then
    (cd backend && \
      { test -z "$(gofmt -l .)" && echo "gofmt clean" || { echo "gofmt issues"; exit 1; }; } && \
      go vet ./... && \
      go test ./... -cover) \
      && ok "backend checks passed" || bad "backend checks failed"
  else
    skip "go not installed"
  fi
else
  skip "backend/ not scaffolded yet"
fi

step "Frontend checks"
if [ -f frontend/package.json ]; then
  if command -v npm >/dev/null 2>&1; then
    if [ -d frontend/node_modules ]; then
      (cd frontend && npm run lint && npm run test:coverage) \
        && ok "frontend checks passed" || bad "frontend checks failed"
    else
      skip "frontend dependencies not installed (run: cd frontend && npm ci)"
    fi
  else
    skip "npm not installed"
  fi
else
  skip "frontend/ not scaffolded yet"
fi

echo
if [ "$fail" -eq 0 ]; then
  echo "Verification finished: no failures."
else
  echo "Verification finished: FAILURES present (see above)."
fi
exit "$fail"
