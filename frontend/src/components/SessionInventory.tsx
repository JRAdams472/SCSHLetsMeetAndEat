"use client";

import { useCallback, useEffect, useState } from "react";

type SessionEntry = {
  id: string;
  created_at: string;
  expires_at: string;
  ip_address?: string;
  user_agent?: string;
  current: boolean;
};

/**
 * Describes a browser user-agent string in plain language for seniors:
 * "Chrome on Windows", never the raw agent string.
 */
export function describeUserAgent(userAgent: string | undefined): string {
  if (!userAgent) {
    return "Unknown device";
  }
  let browser = "A web browser";
  if (userAgent.includes("Edg/")) {
    browser = "Edge";
  } else if (userAgent.includes("Firefox/")) {
    browser = "Firefox";
  } else if (userAgent.includes("Chrome/")) {
    browser = "Chrome";
  } else if (userAgent.includes("Safari/") && !userAgent.includes("Chrome/")) {
    browser = "Safari";
  }
  let system = "";
  if (userAgent.includes("Windows")) {
    system = " on Windows";
  } else if (userAgent.includes("iPhone")) {
    system = " on an iPhone";
  } else if (userAgent.includes("iPad")) {
    system = " on an iPad";
  } else if (userAgent.includes("Android")) {
    system = " on an Android device";
  } else if (userAgent.includes("Mac OS")) {
    system = " on a Mac";
  } else if (userAgent.includes("Linux")) {
    system = " on Linux";
  }
  return browser + system;
}

/**
 * Everywhere the member is signed in, in plain language, with the ability to
 * end individual sessions or every other session at once (finding F15).
 */
export default function SessionInventory({ csrfToken }: { csrfToken: string }) {
  const [sessions, setSessions] = useState<SessionEntry[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async (): Promise<SessionEntry[]> => {
    const response = await fetch("/api/v1/auth/sessions", {
      headers: { "X-CSRF-Token": csrfToken },
      cache: "no-store",
    });
    if (response.ok) {
      const body = (await response.json()) as { sessions?: SessionEntry[] };
      return body.sessions ?? [];
    }
    return [];
  }, [csrfToken]);

  useEffect(() => {
    let cancelled = false;
    void load().then((entries) => {
      if (!cancelled) {
        setSessions(entries);
      }
    });
    return () => {
      cancelled = true;
    };
  }, [load]);

  async function run(action: () => Promise<Response>, success: string) {
    setError(null);
    setMessage(null);
    setBusy(true);
    try {
      const response = await action();
      if (!response.ok) {
        throw new Error("That did not work. Please try again.");
      }
      setMessage(success);
      setSessions(await load());
    } catch (problem) {
      setError(problem instanceof Error ? problem.message : "Something went wrong. Please try again.");
    }
    setBusy(false);
  }

  function endSession(id: string) {
    void run(
      () =>
        fetch(`/api/v1/auth/sessions/${encodeURIComponent(id)}`, {
          method: "DELETE",
          headers: { "X-CSRF-Token": csrfToken },
        }),
      "That device has been signed out.",
    );
  }

  function endOthers() {
    void run(
      () =>
        fetch("/api/v1/auth/sign-out-everywhere", {
          method: "POST",
          headers: { "X-CSRF-Token": csrfToken, "Content-Type": "application/json" },
          body: "{}",
        }),
      "Every other device has been signed out.",
    );
  }

  if (sessions === null) {
    return <p>Checking where you are signed in…</p>;
  }

  const others = sessions.filter((session) => !session.current);

  return (
    <div className="auth-form session-inventory">
      <h2 className="auth-success-title">Where you are signed in</h2>
      <p>
        These devices are currently signed in to your account. If you see one you do not
        recognize, sign it out — and let an organizer know.
      </p>

      <ul className="passkey-list">
        {sessions.map((session) => (
          <li key={session.id}>
            {describeUserAgent(session.user_agent)}
            {session.current ? " — this device" : ""}
            , signed in {new Date(session.created_at).toLocaleDateString()}
            {!session.current ? (
              <>
                {" "}
                <button
                  type="button"
                  className="button button-small"
                  disabled={busy}
                  onClick={() => endSession(session.id)}
                >
                  Sign out
                </button>
              </>
            ) : null}
          </li>
        ))}
      </ul>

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

      {others.length > 0 ? (
        <div className="passkey-actions">
          <button type="button" className="button" disabled={busy} onClick={endOthers}>
            {busy ? "Working…" : "Sign out all other devices"}
          </button>
        </div>
      ) : null}
    </div>
  );
}
