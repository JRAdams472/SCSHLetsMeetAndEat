"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";
import { ATTESTATION_METHODS, canAdminister, isSuperuser, roleLabel } from "@/lib/roles";

/**
 * One member row with its enable/disable control and — for superusers —
 * the administrator appointment controls. Both are serious actions:
 * disabling asks once in plain language, and promoting a member to
 * administrator requires the superuser to record how they verified the
 * member's identity out of band, because an administrator can see every
 * member's details and change the site.
 */

export interface UserRowProps {
  user: {
    id: number;
    email: string;
    display_name: string;
    role: string;
    disabled: boolean;
  };
  csrfToken: string;
  /** The signed-in viewer's own id, so they cannot act on themselves. */
  currentUserId: number;
  /** The signed-in viewer's role — only superusers see appointment controls. */
  currentUserRole: string;
}

type RowState = "idle" | "confirming-disable" | "confirming-promote" | "confirming-demote" | "confirming-delete";

export default function UserRow({ user, csrfToken, currentUserId, currentUserRole }: UserRowProps) {
  const router = useRouter();
  const [state, setState] = useState<RowState>("idle");
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const [attestation, setAttestation] = useState("");
  const isSelf = user.id === currentUserId;
  const viewerIsSuperuser = isSuperuser(currentUserRole);
  const targetIsPrivileged = canAdminister(user.role);
  const badge = roleLabel(user.role);

  // Only superusers may enable/disable privileged accounts; admins manage
  // ordinary members only. This mirrors the backend rule.
  const canToggleDisabled = !isSelf && (!targetIsPrivileged || viewerIsSuperuser);
  // Appointment controls are exclusively the superuser's, and never apply
  // to other superusers (their role can only change offline).
  const canAppoint = viewerIsSuperuser && !isSelf && !isSuperuser(user.role);
  // Account deletion (finding F12) mirrors the backend rule: admins may
  // delete members, only a superuser may delete an administrator, and
  // superuser accounts are never deleted here.
  const canDelete = !isSelf && !isSuperuser(user.role) && (!targetIsPrivileged || viewerIsSuperuser);

  async function callApi(path: string, method: string, body: unknown): Promise<boolean> {
    try {
      const response = await fetch(path, {
        method,
        headers: {
          "Content-Type": "application/json",
          "X-CSRF-Token": csrfToken,
        },
        body: JSON.stringify(body),
      });
      return response.ok;
    } catch {
      return false;
    }
  }

  async function run(action: () => Promise<boolean>) {
    setBusy(true);
    setFailed(false);
    const ok = await action();
    setBusy(false);
    if (!ok) {
      setFailed(true);
      return;
    }
    setState("idle");
    setAttestation("");
    router.refresh();
  }

  function setDisabled(disabled: boolean) {
    return run(() =>
      callApi(`/api/v1/admin/users/${user.id}`, "PATCH", { disabled }),
    );
  }

  function promote() {
    return run(() =>
      callApi(`/api/v1/admin/users/${user.id}/role`, "POST", {
        role: "admin",
        attestation_method: attestation,
      }),
    );
  }

  function demote() {
    return run(() =>
      callApi(`/api/v1/admin/users/${user.id}/role`, "POST", { role: "member" }),
    );
  }

  function deleteAccount() {
    return run(async () => {
      try {
        const response = await fetch(`/api/v1/admin/users/${user.id}`, {
          method: "DELETE",
          headers: { "X-CSRF-Token": csrfToken },
        });
        return response.ok;
      } catch {
        return false;
      }
    });
  }

  // Operator-assisted account recovery (documented for email-off sites):
  // confirm identity in person, or issue a one-time reset link to hand to
  // the member directly.
  const [resetLink, setResetLink] = useState<string | null>(null);
  const [attested, setAttested] = useState(false);
  const viewerIsOperator = canAdminister(currentUserRole);
  const canOperate = viewerIsOperator && !isSelf;

  function attestIdentity() {
    return run(async () => {
      const ok = await callApi(`/api/v1/admin/users/${user.id}/attest`, "POST", { method: "in-person" });
      if (ok) {
        setAttested(true);
      }
      return ok;
    });
  }

  function issueResetLink() {
    return run(async () => {
      try {
        const response = await fetch(`/api/v1/admin/users/${user.id}/reset-link`, {
          method: "POST",
          headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken },
          body: "{}",
        });
        if (!response.ok) {
          return false;
        }
        const body = (await response.json()) as { reset_url?: string };
        if (!body.reset_url) {
          return false;
        }
        setResetLink(body.reset_url);
        return true;
      } catch {
        return false;
      }
    });
  }

  return (
    <tr className={user.disabled ? "user-row-disabled" : undefined}>
      <td>
        <strong>{user.display_name}</strong>
        {badge ? <span className="user-role-badge">{badge}</span> : null}
        <br />
        <a href={`mailto:${user.email}`} className="roster-email">
          {user.email}
        </a>
      </td>
      <td>
        {user.disabled ? (
          <span className="user-status user-status-disabled">Disabled — cannot sign in</span>
        ) : (
          <span className="user-status user-status-active">Active</span>
        )}
      </td>
      <td className="user-row-actions">
        {isSelf ? <span className="form-help">This is your own account</span> : null}
        {canOperate && !targetIsPrivileged ? (
          <span className="operator-tools">
            {attested ? (
              <span className="form-help">Identity confirmed in person</span>
            ) : (
              <button type="button" className="button button-small" disabled={busy} onClick={() => void attestIdentity()}>
                Confirm identity
              </button>
            )}
            <button
              type="button"
              className="button button-small"
              disabled={busy || !attested}
              title={attested ? undefined : "Confirm the member's identity first"}
              onClick={() => void issueResetLink()}
            >
              Reset link
            </button>
            {!attested ? (
              <span className="form-help">Confirm identity before issuing a reset link.</span>
            ) : null}
            {resetLink ? (
              <span className="operator-reset-link">
                <label htmlFor={`reset-link-${user.id}`} className="form-help">
                  One-time reset link — copy it and hand it to the member. It works once, within 24 hours.
                </label>
                <input id={`reset-link-${user.id}`} type="text" readOnly value={resetLink} onFocus={(e) => e.target.select()} />
              </span>
            ) : null}
          </span>
        ) : null}

        {state === "confirming-promote" ? (
          <div className="disable-confirm role-confirm">
            <p className="disable-confirm-text">
              Make {user.display_name} an administrator? They will be able to manage events,
              pages, and members. First record how you verified their identity — this is
              written to the audit log.
            </p>
            <fieldset className="attestation-fieldset">
              <legend>How did you verify their identity?</legend>
              {ATTESTATION_METHODS.map((method) => (
                <label key={method.value} className="attestation-option">
                  <input
                    type="radio"
                    name={`attestation-${user.id}`}
                    value={method.value}
                    checked={attestation === method.value}
                    onChange={() => setAttestation(method.value)}
                    disabled={busy}
                  />
                  <span>
                    <strong>{method.label}</strong> — {method.help}
                  </span>
                </label>
              ))}
            </fieldset>
            <button
              type="button"
              className="button button-danger"
              disabled={busy || attestation === ""}
              onClick={() => void promote()}
            >
              {busy ? "Working…" : "Yes, make them an administrator"}
            </button>
            <button
              type="button"
              className="button button-secondary"
              disabled={busy}
              onClick={() => {
                setState("idle");
                setAttestation("");
              }}
            >
              Cancel
            </button>
          </div>
        ) : null}

        {state === "confirming-demote" ? (
          <span className="disable-confirm">
            <span className="disable-confirm-text">
              Remove {user.display_name} as an administrator? They become an ordinary member
              and are signed out everywhere.
            </span>
            <button
              type="button"
              className="button button-danger"
              disabled={busy}
              onClick={() => void demote()}
            >
              Yes, remove administrator
            </button>
            <button
              type="button"
              className="button button-secondary"
              onClick={() => setState("idle")}
            >
              Cancel
            </button>
          </span>
        ) : null}

        {state === "confirming-delete" ? (
          <span className="disable-confirm">
            <span className="disable-confirm-text">
              Permanently delete {user.display_name}&rsquo;s account? This cannot be undone: their
              sign-in and personal details are removed and any upcoming dinners they signed up for
              are cancelled.
            </span>
            <button
              type="button"
              className="button button-danger"
              disabled={busy}
              onClick={() => void deleteAccount()}
            >
              Yes, delete permanently
            </button>
            <button
              type="button"
              className="button button-secondary"
              onClick={() => setState("idle")}
            >
              Cancel
            </button>
          </span>
        ) : null}

        {state === "confirming-disable" ? (
          <span className="disable-confirm">
            <span className="disable-confirm-text">
              Disable {user.display_name}? They are signed out immediately and cannot sign back
              in.
            </span>
            <button
              type="button"
              className="button button-danger"
              disabled={busy}
              onClick={() => void setDisabled(true)}
            >
              Yes, disable
            </button>
            <button
              type="button"
              className="button button-secondary"
              onClick={() => setState("idle")}
            >
              Cancel
            </button>
          </span>
        ) : null}

        {state === "idle" ? (
          <span className="user-action-buttons">
            {canAppoint && user.role === "member" && !user.disabled ? (
              <button
                type="button"
                className="button button-secondary"
                onClick={() => setState("confirming-promote")}
              >
                Make administrator
              </button>
            ) : null}
            {canAppoint && user.role === "admin" ? (
              <button
                type="button"
                className="button button-secondary"
                onClick={() => setState("confirming-demote")}
              >
                Remove administrator
              </button>
            ) : null}
            {canToggleDisabled ? (
              user.disabled ? (
                <button
                  type="button"
                  className="button button-secondary"
                  disabled={busy}
                  onClick={() => void setDisabled(false)}
                >
                  Re-enable this member
                </button>
              ) : (
                <button
                  type="button"
                  className="button button-danger"
                  onClick={() => setState("confirming-disable")}
                >
                  Disable this member
                </button>
              )
            ) : null}
            {canDelete ? (
              <button
                type="button"
                className="button button-danger"
                onClick={() => setState("confirming-delete")}
              >
                Delete account
              </button>
            ) : null}
          </span>
        ) : null}

        {failed ? (
          <p className="form-error" role="alert">
            That did not go through. Please try again.
          </p>
        ) : null}
      </td>
    </tr>
  );
}
