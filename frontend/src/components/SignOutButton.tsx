"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

/**
 * Sign-out control rendered inside the header navigation. Uses the
 * server-resolved CSRF token for the session and returns the visitor to a
 * signed-out homepage.
 */
export default function SignOutButton({ csrfToken }: { csrfToken: string }) {
  const router = useRouter();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);

  async function signOut() {
    setBusy(true);
    setFailed(false);
    try {
      const response = await fetch("/api/v1/auth/logout", {
        method: "POST",
        headers: { "X-CSRF-Token": csrfToken },
      });
      if (!response.ok) {
        setFailed(true);
        setBusy(false);
        return;
      }
      router.push("/");
      router.refresh();
    } catch {
      setFailed(true);
      setBusy(false);
    }
  }

  return (
    <span className="signout-wrap">
      <button type="button" className="nav-signout" onClick={signOut} disabled={busy}>
        {busy ? "Signing out…" : "Sign Out"}
      </button>
      {failed ? (
        <span role="alert" className="signout-error">
          Sign-out did not complete. Please try again.
        </span>
      ) : null}
    </span>
  );
}
