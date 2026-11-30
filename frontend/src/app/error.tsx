"use client";

import Link from "next/link";

/**
 * Honest degradation (finding F2): when the backend is unreachable or
 * throttling, the member sees a clear explanation and a way to retry —
 * never a silent empty calendar or a misleading signed-out header.
 *
 * This boundary is deliberately self-contained: it cannot reuse the normal
 * site header because that header itself asks the backend who is signed in,
 * which is exactly what may be failing.
 */
export default function GlobalError({
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  return (
    <main className="page-main">
      <div className="content-card auth-card">
        <h1 className="page-title">We are having trouble loading this page</h1>
        <p>
          The site is busy or temporarily unavailable. Nothing is wrong with your account —
          please wait a moment and try again.
        </p>
        <p>
          <button type="button" className="button-primary" onClick={reset}>
            Try again
          </button>
        </p>
        <p>
          If this keeps happening, you can <Link href="/">return to the home page</Link> or
          come back a little later.
        </p>
      </div>
    </main>
  );
}
