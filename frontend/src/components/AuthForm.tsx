"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { safeNextPath } from "@/lib/redirect";
import { preSessionFetch } from "@/lib/precsrf";
import ResendVerificationForm from "@/components/ResendVerificationForm";
import { useState } from "react";

/**
 * Sign-in and registration forms with large labels, explicit helper text,
 * and plain-language errors — written for members who may not be comfortable
 * with computers. On success the visitor returns to the page they came from.
 */

type Mode = "signin" | "register";

export default function AuthForm({ mode, next }: { mode: Mode; next: string }) {
  const router = useRouter();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [needsVerification, setNeedsVerification] = useState(false);
  const [registered, setRegistered] = useState(false);

  const isRegister = mode === "register";

  async function readError(response: Response): Promise<string> {
    try {
      const body = (await response.json()) as { error?: { code?: string; message?: string } };
      const code = body.error?.code;
      if (response.status === 401 || code === "invalid_credentials") {
        return "That email and password combination did not match an account. Check both and try again.";
      }
      if (code === "account_disabled") {
        return "This account has been disabled. Please contact the club for help.";
      }
      if (code === "verification_required") {
        setNeedsVerification(true);
        return "Your account is not verified yet, so you cannot sign in. Did the verification email get lost? You can have a new one sent below.";
      }
      if (response.status === 429) {
        return "Too many attempts too quickly. Please wait a minute and try again.";
      }
      return body.error?.message ?? "Something went wrong. Please try again.";
    } catch {
      return "Something went wrong. Please try again.";
    }
  }

  function validate(): string | null {
    if (!email.includes("@")) {
      return "Please enter your full email address, including the @ sign.";
    }
    if (password.length < 12) {
      return "Your password must be at least 12 characters long.";
    }
    if (isRegister && displayName.trim().length < 2) {
      return "Please enter the name you want neighbors to see.";
    }
    return null;
  }

  async function submit() {
    setError(null);
    setNeedsVerification(false);
    const problem = validate();
    if (problem) {
      setError(problem);
      return;
    }
    setBusy(true);
    try {
      const payload: Record<string, string> = { email: email.trim(), password };
      if (isRegister) {
        payload.display_name = displayName.trim();
      }
      const response = await preSessionFetch(
        isRegister ? "/api/v1/auth/register" : "/api/v1/auth/login",
        payload,
      );
      if (!response.ok) {
        setError(await readError(response));
        setBusy(false);
        return;
      }
      if (isRegister) {
        // Registration never creates a session: the member signs in next.
        // The response is deliberately identical whether the address was
        // available or already registered.
        setRegistered(true);
        setBusy(false);
        return;
      }
      router.push(safeNextPath(next, window.location.origin));
      router.refresh();
    } catch {
      setError("The server could not be reached. Check your connection and try again.");
      setBusy(false);
    }
  }

  if (registered) {
    return (
      <div className="auth-form" role="status">
        <h2 className="auth-success-title">Your account is ready</h2>
        <p>
          If this email address was available, your account has been created. Check your inbox for
          a verification email — open the link in it once, then sign in.
        </p>
        <p>
          If no verification email arrives, email delivery may be turned off on this site — ask an
          organizer to confirm your identity in person instead.
        </p>
        <Link className="button button-primary" href={`/signin?next=${encodeURIComponent(next)}`}>
          Continue to sign in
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
      {isRegister ? (
        <div className="form-field">
          <label htmlFor="auth-name">Your name</label>
          <input
            id="auth-name"
            type="text"
            autoComplete="name"
            value={displayName}
            onChange={(change) => setDisplayName(change.target.value)}
          />
          <p className="form-help">This is the name neighbors see, for example “Mary Smith”.</p>
        </div>
      ) : null}

      <div className="form-field">
        <label htmlFor="auth-email">Email address</label>
        <input
          id="auth-email"
          type="email"
          autoComplete="email"
          required
          value={email}
          onChange={(change) => setEmail(change.target.value)}
        />
      </div>

      <div className="form-field">
        <label htmlFor="auth-password">Password</label>
        <input
          id="auth-password"
          type="password"
          autoComplete={isRegister ? "new-password" : "current-password"}
          required
          value={password}
          onChange={(change) => setPassword(change.target.value)}
        />
        {isRegister ? (
          <p className="form-help">
            Use at least 12 characters. A short sentence you can remember works well.
          </p>
        ) : null}
      </div>

      {error ? (
        <p role="alert" className="form-error">
          {error}
        </p>
      ) : null}
      {needsVerification ? <ResendVerificationForm email={email} /> : null}

      <button type="submit" className="button button-primary" disabled={busy}>
        {busy
          ? isRegister
            ? "Creating your account…"
            : "Signing you in…"
          : isRegister
            ? "Create my account"
            : "Sign in"}
      </button>

      <p className="auth-switch">
        {isRegister ? (
          <>
            Already have an account? <Link href={`/signin?next=${encodeURIComponent(next)}`}>Sign in</Link>
          </>
        ) : (
          <>
            New to the club site?{" "}
            <Link href={`/register?next=${encodeURIComponent(next)}`}>Create an account</Link>
            {" · "}
            <Link href="/forgot-password">Forgot your password?</Link>
          </>
        )}
      </p>
    </form>
  );
}
