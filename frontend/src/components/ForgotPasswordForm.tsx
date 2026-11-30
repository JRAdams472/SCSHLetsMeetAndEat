"use client";

import Link from "next/link";
import { useState } from "react";
import { preSessionFetch } from "@/lib/precsrf";

/** Requests a reset link. The confirmation is deliberately identical whether
 * or not the address has an account — the form never reveals which. */
export default function ForgotPasswordForm() {
  const [email, setEmail] = useState("");
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function submit() {
    setError(null);
    if (!email.includes("@")) {
      setError("Please enter your full email address, including the @ sign.");
      return;
    }
    setBusy(true);
    try {
      const response = await preSessionFetch("/api/v1/auth/forgot-password", { email: email.trim() });
      if (response.ok) {
        setSent(true);
      } else {
        setError("Something went wrong. Please try again in a moment.");
      }
    } catch {
      setError("The server could not be reached. Check your connection and try again.");
    }
    setBusy(false);
  }

  if (sent) {
    return (
      <div role="status">
        <h2 className="auth-success-title">Check your email</h2>
        <p>
          If an account exists for that address, a reset link is on its way. The link works once
          and expires after one hour.
        </p>
        <p>
          If no email arrives, email delivery may be turned off on this site — ask an organizer
          for help resetting your password in person.
        </p>
        <Link className="button button-primary" href="/signin">
          Back to sign in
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
      <p>Enter the email address you registered with and we will email you a reset link.</p>
      <div className="form-field">
        <label htmlFor="forgot-email">Email address</label>
        <input
          id="forgot-email"
          type="email"
          autoComplete="email"
          required
          value={email}
          onChange={(change) => setEmail(change.target.value)}
        />
      </div>
      {error ? (
        <p role="alert" className="form-error">
          {error}
        </p>
      ) : null}
      <button type="submit" className="button button-primary" disabled={busy}>
        {busy ? "Sending…" : "Send me a reset link"}
      </button>
    </form>
  );
}
