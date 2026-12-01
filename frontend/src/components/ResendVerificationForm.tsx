"use client";

import { useState } from "react";
import { preSessionFetch } from "@/lib/precsrf";

/**
 * Requests a fresh verification email without needing a sign-in first. The
 * members who need this most are exactly the ones who cannot sign in — their
 * first verification email was lost, deleted, or expired — so this works
 * with nothing more than the email address they registered with.
 */
export default function ResendVerificationForm({ email: initialEmail = "" }: { email?: string }) {
  const [email, setEmail] = useState(initialEmail);
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState(false);
  const [failed, setFailed] = useState(false);

  async function send() {
    setBusy(true);
    setFailed(false);
    try {
      const response = await preSessionFetch("/api/v1/auth/request-verification", {
        email: email.trim(),
      });
      if (response.ok) {
        setSent(true);
      } else {
        setFailed(true);
      }
    } catch {
      setFailed(true);
    }
    setBusy(false);
  }

  if (sent) {
    return (
      <div role="status" className="resend-verification">
        <p>
          <strong>Done — please check your inbox.</strong> If that address is registered and still
          needs verification, a new verification email is on its way. It can take a few minutes to
          arrive, and sometimes lands in the junk or spam folder.
        </p>
      </div>
    );
  }

  // A div, not a form: this renders inside the sign-in form, and nested
  // forms are invalid HTML — the browser discards the inner form tag, which
  // breaks React's event wiring and turns the button into a page-reloading
  // native submit. Enter in the email field is handled explicitly below.
  return (
    <div className="resend-verification">
      <div className="form-field">
        <label htmlFor="resend-email">Your email address</label>
        <input
          id="resend-email"
          type="email"
          autoComplete="email"
          required
          value={email}
          onChange={(change) => setEmail(change.target.value)}
          onKeyDown={(key) => {
            if (key.key === "Enter") {
              key.preventDefault();
              void send();
            }
          }}
        />
      </div>
      {failed ? (
        <p role="alert" className="form-error">
          The email could not be sent right now. Please try again in a moment.
        </p>
      ) : null}
      <button
        type="button"
        className="button button-primary"
        disabled={busy || !email.includes("@")}
        onClick={() => void send()}
      >
        {busy ? "Sending…" : "Email me a new verification link"}
      </button>
    </div>
  );
}
