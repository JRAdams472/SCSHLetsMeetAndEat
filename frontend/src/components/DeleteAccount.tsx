"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";

/**
 * Self-service account deletion (finding F12). Requires the member's
 * password so a hijacked session alone cannot destroy the account, and
 * explains in plain language what happens to their data before they commit.
 */
export default function DeleteAccount({ csrfToken }: { csrfToken: string }) {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function deleteAccount() {
    setBusy(true);
    setError(null);
    try {
      const response = await fetch("/api/v1/me", {
        method: "DELETE",
        headers: {
          "Content-Type": "application/json",
          "X-CSRF-Token": csrfToken,
        },
        body: JSON.stringify({ password }),
      });
      if (!response.ok) {
        const body = (await response.json().catch(() => null)) as {
          error?: { message?: string };
        } | null;
        throw new Error(body?.error?.message ?? "Your account could not be deleted. Please try again.");
      }
      router.push("/");
      router.refresh();
    } catch (problem) {
      setError(problem instanceof Error ? problem.message : "Something went wrong. Please try again.");
      setBusy(false);
    }
  }

  if (!open) {
    return (
      <div className="auth-form">
        <h2 className="auth-success-title">Delete your account</h2>
        <p>
          If you no longer want to use the site, you can delete your account here. This removes your
          sign-in, cancels any upcoming dinners you signed up for, and deletes your personal details.
        </p>
        <button type="button" className="button" onClick={() => setOpen(true)}>
          I want to delete my account
        </button>
      </div>
    );
  }

  return (
    <div className="auth-form">
      <h2 className="auth-success-title">Are you sure?</h2>
      <p>
        <strong>This cannot be undone.</strong> Your account will be deleted right away, any upcoming
        dinners you signed up for will be cancelled so others can take your place, and you will be
        signed out of every device.
      </p>
      <label className="field">
        <span>Enter your password to confirm</span>
        <input
          type="password"
          value={password}
          onChange={(event) => setPassword(event.target.value)}
          autoComplete="current-password"
        />
      </label>
      {error ? (
        <p role="alert" className="form-error">
          {error}
        </p>
      ) : null}
      <div className="passkey-actions">
        <button
          type="button"
          className="button button-primary"
          disabled={busy || password === ""}
          onClick={() => void deleteAccount()}
        >
          {busy ? "Deleting…" : "Delete my account permanently"}
        </button>
        <button type="button" className="button" disabled={busy} onClick={() => setOpen(false)}>
          Keep my account
        </button>
      </div>
    </div>
  );
}
