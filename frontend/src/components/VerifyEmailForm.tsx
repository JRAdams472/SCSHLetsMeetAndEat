"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { preSessionFetch } from "@/lib/precsrf";
import ResendVerificationForm from "@/components/ResendVerificationForm";

/** Redeems the verification link token once, then points the member at sign-in. */
export default function VerifyEmailForm() {
  const params = useSearchParams();
  const token = params.get("token") ?? "";
  const [state, setState] = useState<"working" | "ok" | "failed">(token ? "working" : "failed");

  useEffect(() => {
    if (!token) {
      return;
    }
    let cancelled = false;
    void preSessionFetch("/api/v1/auth/verify-email", { token })
      .then((response) => {
        if (!cancelled) {
          setState(response.ok ? "ok" : "failed");
        }
      })
      .catch(() => {
        if (!cancelled) {
          setState("failed");
        }
      });
    return () => {
      cancelled = true;
    };
  }, [token]);

  if (state === "working") {
    return <p>Verifying your email address…</p>;
  }
  if (state === "ok") {
    return (
      <div role="status">
        <h2 className="auth-success-title">Your email address is verified</h2>
        <p>You can now sign in with your email address and password.</p>
        <Link className="button button-primary" href="/signin">
          Sign in
        </Link>
      </div>
    );
  }
  return (
    <div role="alert">
      <h2 className="auth-success-title">This link did not work</h2>
      <p>
        Verification links work once and expire after 24 hours. You can get a new one sent to
        your email address right here:
      </p>
      <ResendVerificationForm />
      <p>
        If the email never arrives, ask an organizer to confirm your identity in person instead.
      </p>
      <Link className="button button-secondary" href="/signin">
        Back to sign in
      </Link>
    </div>
  );
}
