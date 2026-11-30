# Security Phase 1 (MPE-335) Proof — Superuser, offline bootstrap, exclusive admin appointments

## What shipped

- **Roles**: `member` / `host` / `admin` / `superuser`, enforced in the database CHECK constraint (migration `0003_superuser.sql`, users-table rebuild) and in one shared backend capability check (`store.CanAdminister`) — no endpoint compares literal role strings (finding F11).
- **Bootstrap removed**: registration always creates a member, even for the former bootstrap address (regression test). The server **refuses to start** if `BOOTSTRAP_ADMIN_EMAIL` is still set — verified live (logs below).
- **Offline provisioner** (`cmd/provision-superuser`): one-shot, interactive hidden password prompt (never a flag/env var), refuses existing superuser or existing email, writes a `provision` audit event.
- **Role endpoint** `POST /api/v1/admin/users/{id}/role` — superuser-only. Promotions require a recorded attestation method (`in-person` / `phone` / `video`); the web can never grant the `superuser` role; self-changes rejected; all sessions of the affected account revoked on any role change; demotions need no attestation.
- **Last-superuser floor** in the store's immediate transaction: the final active superuser cannot be demoted or disabled (409 `last_superuser`).
- **Privileged-account protection**: ordinary admins cannot disable admin/superuser accounts (403); superusers can.
- **Append-only audit trail** (`role_audit_events`) + **identity attestations** table — no credentials or tokens ever recorded.
- **Frontend**: shared `lib/roles.ts` helper used by the header and admin guard; superuser-only promotion UI with attestation confirmation in plain language; ordinary admins see no appointment controls.

## Live verification (Docker, real volume)

1. **Fail-closed startup** — with a stale `BOOTSTRAP_ADMIN_EMAIL` in `.env` the backend crash-loops with:
   `ERROR server exited with error error="BOOTSTRAP_ADMIN_EMAIL is no longer supported and must be removed from the environment — use the offline provision-superuser command instead (see docs/operations.md)"`
2. **Migration preservation** — existing volume migrated `0001→0003`; pre-existing `admin@example.com` kept role `admin`, members kept `member`, dependent rows intact (also covered by `TestSuperuserMigrationPreservesExistingData`, which additionally verifies FK enforcement is re-enabled after migration).
3. **Provisioner run** — created `super@example.com` with hidden password input; second run refused: `a superuser already exists — use the admin interface to manage roles instead`.
4. **Browser promotion flow** (Playwright): signed in as superuser → Members → "Make administrator" for Mary Smith → confirmation required attestation method (confirm button disabled until chosen) → promoted. Database afterwards: `role_audit_events` row `promote | member→admin | in-person`, `identity_attestations` row `in-person`, **Mary's sessions = 0 (revoked)**. UI shows her Administrator badge.
5. **Negative browser test**: signed in as an ordinary admin — no "Make administrator"/"Remove administrator" buttons anywhere, and no disable controls on privileged accounts.
6. **Phone width (390px)**: zero horizontal overflow on the members page.

## Test results

- Backend: all packages pass. API coverage **88.6%**, store, middleware 97.3%, provisioner `run()` 87.9% (package total 75% — the remainder is `main()` and the interactive-TTY branch, which cannot be exercised without a real terminal).
- New regression coverage: direct escalation attempts, promotion without attestation, non-superuser rejection, web superuser-grant refusal, self-change refusal, last-superuser demote/disable, privileged-account disable rules, session revocation on role change, migration with pre-existing data + FK re-enablement, provisioner one-shot/existing-email/arg-validation/mismatched-password paths.
- Frontend: **168/168 tests** pass, coverage ~94%; eslint clean; `tsc` clean; production build passes.
- Real bug found by browser verification and fixed: a ternary-precedence error hid the Admin nav link for all privileged users; regression tests added for admin/superuser/member link visibility.

## Screenshots

- `docs/screenshots/mpe335-promotion-attestation.png` — promotion confirmation with required attestation methods, confirm disabled until chosen.
- `docs/screenshots/mpe335-members-after-promotion.png` — Mary Smith with Administrator badge after promotion.
- `docs/screenshots/mpe335-admin-view-no-appointment-controls.png` — ordinary admin's view: no appointment controls.
