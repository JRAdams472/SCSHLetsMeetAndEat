"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useState } from "react";
import { preSessionFetch } from "@/lib/precsrf";

/** Redeems a single-use reset token. A successful reset signs out every
 * device, so the member signs in fresh afterwards. */
export default function ResetPasswordForm() {
  const params = useSearchParams();
  const token = params.get("token") ?? "";
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function submit() {
    setError(null);
    if (password.length < 12) {
      setError("Your password must be at least 12 characters long.");
      return;
    }
    if (password !== confirm) {
      setError("The two passwords do not match. Please retype them.");
      return;
    }
    setBusy(true);
    try {
      const response = await preSessionFetch("/api/v1/auth/reset-password", { token, password });
      if (response.ok) {
        setDone(true);
      } else {
        const body = (await response.json().catch(() => ({}))) as {
          error?: { code?: string; message?: string };
        };
        if (body.error?.code === "invalid_token") {
          setError("This reset link is invalid, already used, or expired. Please request a fresh one.");
        } else {
          setError(body.error?.message ?? "Something went wrong. Please try again.");
        }
      }
    } catch {
      setError("The server could not be reached. Check your connection and try again.");
    }
    setBusy(false);
  }

  if (!token) {
    return (
      <p role="alert">
        This page needs the link from your reset email. Please open the full link again, or{" "}
        <Link href="/forgot-password">request a fresh one</Link>.
      </p>
    );
  }

  if (done) {
    return (
      <div role="status">
        <h2 className="auth-success-title">Your password has been changed</h2>
        <p>For your safety, you have been signed out on every device. Sign in with your new password.</p>
        <Link className="button button-primary" href="/signin">
          Sign in
        </Link>
      </div>
    );
  }

  return (
    <form
      className="auth-form"
      onSubmit={(submitEvent) => {
        submitEvent.preventDefault();
        void submit();
      }}
    >
      <div className="form-field">
        <label htmlFor="reset-password">New password</label>
        <input
          id="reset-password"
          type="password"
          autoComplete="new-password"
          required
          value={password}
          onChange={(change) => setPassword(change.target.value)}
        />
        <p className="form-help">Use at least 12 characters. A short sentence you can remember works well.</p>
      </div>
      <div className="form-field">
        <label htmlFor="reset-confirm">Retype the new password</label>
        <input
          id="reset-confirm"
          type="password"
          autoComplete="new-password"
          required
          value={confirm}
          onChange={(change) => setConfirm(change.target.value)}
        />
      </div>
      {error ? (
        <p role="alert" className="form-error">
          {error}
        </p>
      ) : null}
      <button type="submit" className="button button-primary" disabled={busy}>
        {busy ? "Changing your password…" : "Change my password"}
      </button>
    </form>
  );
}
