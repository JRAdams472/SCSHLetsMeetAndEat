"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState, useSyncExternalStore } from "react";
import { enrollPasskey, passkeysSupported, removePasskey, verifyPasskey } from "@/lib/passkeys";
import { safeNextPath } from "@/lib/redirect";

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
export default function SecurityPanel({
  csrfToken,
  next = null,
  isAdmin = false,
}: {
  csrfToken: string | null;
  next?: string | null;
  isAdmin?: boolean;
}) {
  const router = useRouter();
  // passkeysSupported() differs between server (no window) and browser, so
  // reading it directly causes a hydration mismatch that discards the server
  // HTML. useSyncExternalStore is the sanctioned primitive: hydration renders
  // with the server snapshot (assume support — nearly every current browser
  // has it), then React re-renders with the real answer on genuinely
  // unsupported browsers.
  const supported = useSyncExternalStore(
    () => () => {},
    () => passkeysSupported(),
    () => true,
  );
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
      return body.passkeys ?? [];
    }
    return [];
  }

  useEffect(() => {
    if (!csrfToken) {
      return;
    }
    let cancelled = false;
    void loadPasskeys(csrfToken).then((keys) => {
      if (!cancelled) {
        setPasskeys(keys);
      }
    });
    return () => {
      cancelled = true;
    };
     
  }, [csrfToken]);

  async function run(action: () => Promise<void>, success: string) {
    setError(null);
    setMessage(null);
    setBusy(true);
    try {
      await action();
      setMessage(success);
      if (csrfToken) {
        setPasskeys(await loadPasskeys(csrfToken));
      }
    } catch (problem) {
      setError(problem instanceof Error ? problem.message : "Something went wrong. Please try again.");
    }
    setBusy(false);
  }

  if (!csrfToken) {
    return (
      <p>
        Please <Link href="/signin">sign in</Link> to manage your account security.
      </p>
    );
  }

  if (!supported) {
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
      {isAdmin && next ? (
        <p role="status">
          <strong>One more step before the admin area opens.</strong> Please verify your passkey
          below — or set one up if this is your first time. You will be taken to the admin area
          right after.
        </p>
      ) : null}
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
              <span>
                {key.label} — added {new Date(key.created_at).toLocaleDateString()}
              </span>{" "}
              <button
                type="button"
                className="button button-small"
                disabled={busy || !csrfToken}
                onClick={() => {
                  if (!csrfToken) {
                    return;
                  }
                  const token = csrfToken;
                  if (window.confirm(`Remove ${key.label}? You will no longer be able to use it to verify your identity.`)) {
                    void run(() => removePasskey(token, key.id), `${key.label} was removed.`);
                  }
                }}
              >
                Remove
              </button>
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
              void (async () => {
                setError(null);
                setMessage(null);
                setBusy(true);
                try {
                  await verifyPasskey(csrfToken);
                  setPasskeys(await loadPasskeys(csrfToken));
                  if (next) {
                    // The whole point of the step-up: take the administrator
                    // straight to the area they were trying to reach.
                    router.push(safeNextPath(next, window.location.origin));
                    router.refresh();
                    return;
                  }
                  setMessage("Verified — the admin area is unlocked for this sign-in.");
                } catch (problem) {
                  setError(problem instanceof Error ? problem.message : "Something went wrong. Please try again.");
                }
                setBusy(false);
              })()
            }
          >
            {busy ? "Working…" : "Verify my passkey now"}
          </button>
        ) : null}
      </div>
    </div>
  );
}
