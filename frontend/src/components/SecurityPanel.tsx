"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { fetchMe } from "@/lib/api";
import { enrollPasskey, passkeysSupported, verifyPasskey } from "@/lib/passkeys";

type Passkey = {
  id: number;
  label: string;
  created_at: string;
  last_used_at: string | null;
};

/**
 * Passkey management. Administrators and the superuser must enroll a passkey
 * and verify it each sign-in before the admin area unlocks; members may use
 * one optionally. Written in plain language for non-technical members.
 */
export default function SecurityPanel() {
  const [csrfToken, setCsrfToken] = useState<string | null>(null);
  const [signedIn, setSignedIn] = useState<boolean | null>(null);
  const [passkeys, setPasskeys] = useState<Passkey[]>([]);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function loadPasskeys(token: string) {
    const response = await fetch("/api/v1/auth/passkeys", {
      headers: { "X-CSRF-Token": token },
      cache: "no-store",
    });
    if (response.ok) {
      const body = (await response.json()) as { passkeys?: Passkey[] };
      setPasskeys(body.passkeys ?? []);
    }
  }

  useEffect(() => {
    void fetchMe().then((session) => {
      if (!session) {
        setSignedIn(false);
        return;
      }
      setSignedIn(true);
      setCsrfToken(session.csrfToken);
      void loadPasskeys(session.csrfToken);
    });
  }, []);

  async function run(action: () => Promise<void>, success: string) {
    setError(null);
    setMessage(null);
    setBusy(true);
    try {
      await action();
      setMessage(success);
      if (csrfToken) {
        await loadPasskeys(csrfToken);
      }
    } catch (problem) {
      setError(problem instanceof Error ? problem.message : "Something went wrong. Please try again.");
    }
    setBusy(false);
  }

  if (signedIn === null) {
    return <p>Loading…</p>;
  }
  if (!signedIn) {
    return (
      <p>
        Please <Link href="/signin">sign in</Link> to manage your account security.
      </p>
    );
  }

  if (!passkeysSupported()) {
    return (
      <p>
        This browser does not support passkeys. If you are an administrator, please use a current
        version of Edge, Chrome, or Safari to set up your security key.
      </p>
    );
  }

  return (
    <div className="auth-form">
      <h2 className="auth-success-title">Your passkeys</h2>
      <p>
        A passkey uses your device&rsquo;s own lock — fingerprint, face, or PIN — instead of a
        password to prove it is really you. Administrators must use one; it keeps the club&rsquo;s
        member list safe even if a password is ever stolen.
      </p>

      {passkeys.length === 0 ? (
        <p>
          <strong>No passkeys yet.</strong> If you are an administrator, you need one before the
          admin area will open.
        </p>
      ) : (
        <ul className="passkey-list">
          {passkeys.map((key) => (
            <li key={key.id}>
              {key.label} — added {new Date(key.created_at).toLocaleDateString()}
            </li>
          ))}
        </ul>
      )}

      {message ? (
        <p role="status" className="form-success">
          {message}
        </p>
      ) : null}
      {error ? (
        <p role="alert" className="form-error">
          {error}
        </p>
      ) : null}

      <div className="passkey-actions">
        <button
          type="button"
          className="button button-primary"
          disabled={busy || !csrfToken}
          onClick={() =>
            csrfToken &&
            void run(
              () => enrollPasskey(csrfToken, `passkey ${passkeys.length + 1}`),
              "Your passkey is set up. You can use it now.",
            )
          }
        >
          {busy ? "Working…" : passkeys.length === 0 ? "Set up my passkey" : "Add another passkey"}
        </button>
        {passkeys.length > 0 ? (
          <button
            type="button"
            className="button"
            disabled={busy || !csrfToken}
            onClick={() =>
              csrfToken &&
              void run(() => verifyPasskey(csrfToken), "Verified — the admin area is unlocked for this sign-in.")
            }
          >
            {busy ? "Working…" : "Verify my passkey now"}
          </button>
        ) : null}
      </div>
    </div>
  );
}
