"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

/**
 * One member row with its enable/disable control. Disabling is a serious
 * action, so it asks once in plain language before doing anything, and the
 * consequence — the member is immediately signed out and cannot sign back
 * in — is stated in the confirmation itself.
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
  /** The signed-in admin's own id, so they cannot disable themselves. */
  currentUserId: number;
}

type RowState = "idle" | "confirming" | "busy" | "error";

export default function UserRow({ user, csrfToken, currentUserId }: UserRowProps) {
  const router = useRouter();
  const [state, setState] = useState<RowState>("idle");
  const isSelf = user.id === currentUserId;

  async function setDisabled(disabled: boolean) {
    setState("busy");
    try {
      const response = await fetch(`/api/v1/admin/users/${user.id}`, {
        method: "PATCH",
        headers: {
          "Content-Type": "application/json",
          "X-CSRF-Token": csrfToken,
        },
        body: JSON.stringify({ disabled }),
      });
      if (!response.ok) {
        setState("error");
        return;
      }
      setState("idle");
      router.refresh();
    } catch {
      setState("error");
    }
  }

  return (
    <tr className={user.disabled ? "user-row-disabled" : undefined}>
      <td>
        <strong>{user.display_name}</strong>
        {user.role === "admin" ? <span className="user-role-badge">Administrator</span> : null}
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
        {isSelf ? (
          <span className="form-help">This is your own account</span>
        ) : user.disabled ? (
          <button
            type="button"
            className="button button-secondary"
            disabled={state === "busy"}
            onClick={() => void setDisabled(false)}
          >
            {state === "busy" ? "Working…" : "Re-enable this member"}
          </button>
        ) : state === "confirming" || state === "busy" ? (
          <span className="disable-confirm">
            <span className="disable-confirm-text">
              Disable {user.display_name}? They are signed out immediately and cannot sign back
              in.
            </span>
            <button
              type="button"
              className="button button-danger"
              disabled={state === "busy"}
              onClick={() => void setDisabled(true)}
            >
              {state === "busy" ? "Working…" : "Yes, disable"}
            </button>
            <button
              type="button"
              className="button button-secondary"
              onClick={() => setState("idle")}
            >
              Cancel
            </button>
          </span>
        ) : (
          <button
            type="button"
            className="button button-danger"
            onClick={() => setState("confirming")}
          >
            Disable this member
          </button>
        )}
        {state === "error" ? (
          <p className="form-error" role="alert">
            That did not go through. Please try again.
          </p>
        ) : null}
      </td>
    </tr>
  );
}
