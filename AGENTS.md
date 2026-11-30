# Project Rules for Devin

## Git and PR Workflow

- Development is phase-based. Each phase is developed on a ticket-prefixed branch, for example `MPE-328-phase-1-infrastructure`.
- Branch names and PR titles must start with the Linear ticket identifier.
- One PR per phase subticket. Do not batch multiple phase tickets into one PR.
- Do not push implementation commits directly to `main` after repository bootstrap.
- Open a PR when a phase is complete, but **never merge a PR without explicit user approval**. This includes documentation PRs unless a local project skill explicitly creates a docs-only exception. No such exception is currently established for this repository.
- Before opening a PR, run all relevant formatting, tests, coverage, lint, build, and Docker verification. Commit generated dependency/file changes intentionally.
- Keep `.devin/*.local.json`, `.env`, secrets, runtime data, and local credentials out of git.

## Linear Workflow

- Work is tracked in Linear team `MPE`, project `MeetAndEat`.
- The MVP parent ticket is `MPE-327`.
- Every phase has a sub-issue under that parent.
- Mark a phase sub-issue **In Progress** when work starts.
- Before requesting merge approval, post proof of completion on the phase sub-issue:
  - build/test/lint/coverage results;
  - Docker Compose verification;
  - Playwright screenshots for user-facing changes;
  - GitHub PR link and CI/check status when available.
- Present the PR link and proof to the user, then wait for explicit approval before merging.

## Coverage and Test Requirements

- Minimum project test coverage: **80% floor, 90% goal** where practical.
- Target project test coverage: **90%**.
- Do not treat target coverage as optional when adding testable logic. If a phase is scaffold-only and cannot meaningfully measure the full project yet, say so explicitly and put executable coverage enforcement in place for subsequent phases.
- New backend services, handlers, validation, signup/capacity logic, auth logic, Markdown rendering, and reminder logic require automated tests.
- Frontend logic and interactive components require tests where practical; critical user flows should receive end-to-end coverage.

## Proof and Verification

For each phase, gather proof using the strongest applicable checks:

- Go: `gofmt`, `go vet`, `go test`, coverage output.
- Frontend: `npm run lint`, `npm test`, coverage, `npm run build`.
- Docker: `docker compose config` and `docker compose up --build` smoke verification.
- UI: capture real browser screenshots with Playwright, desktop and phone widths.
- Security: confirm no secrets are committed and document the baseline controls implemented.

## Wiki and Documentation Management

- Keep `README.md`, `docs/megaplan.md`, `PRODUCT.md`, and `DESIGN.md` current as implementation lands.
- If a GitHub wiki is created for this repository, treat it as user-facing documentation: update it when features ship, include real screenshots for user-facing screens, and do not document imaginary features.
- Do not create wiki or public documentation claims unsupported by implemented behavior.

## Product and Design Authority

- `PRODUCT.md` is durable product truth.
- `DESIGN.md` is the current visual authority while the project is pre-implementation.
- Use the local `.devin/skills` design skills for frontend and copy work.
- The site serves a senior community and there is no phone app. Phone-responsive public and admin experiences are hard requirements.

## Security Baseline

- Never commit secrets or credentials.
- Use parameterized SQL only.
- Use secure, HttpOnly, SameSite cookies for sessions.
- Add CSRF protection for cookie-authenticated mutations.
- Sanitize Markdown-rendered HTML before display.
- Validate input at API boundaries.
- Apply rate limits to authentication, signup, and admin mutation endpoints.
- Enforce admin authorization server-side.
- Enforce disabled-user restrictions on every authenticated request.
