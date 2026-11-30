import type { NextConfig } from "next";

/**
 * The browser talks to the Go backend through the same-origin route handler
 * at src/app/api/v1/[...path]/route.ts, which reads API_INTERNAL_URL at
 * request time. (A next.config rewrite would freeze the backend URL into the
 * build artifact, breaking the same image across environments.)
 */

/**
 * Content-Security-Policy, enforced on every HTML page.
 *
 * - img-src 'self' data: is the browser-level enforcement of finding F13:
 *   event Markdown may only embed site-uploaded images, and even if one
 *   slipped through, the browser itself refuses to fetch a third-party
 *   image — so viewing an event can never disclose a visitor's IP.
 * - script-src/style-src allow inline because the Next.js runtime emits
 *   inline boot scripts and styles; the meaningful protections for this
 *   threat model (no framing, no objects, same-origin forms, no external
 *   images) do not depend on script nonces.
 * - frame-ancestors 'none' is the clickjacking defense (finding F10);
 *   X-Frame-Options below covers browsers too old for CSP2.
 */
const contentSecurityPolicy = [
  "default-src 'self'",
  "script-src 'self' 'unsafe-inline'",
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data:",
  "font-src 'self'",
  "connect-src 'self'",
  "object-src 'none'",
  "base-uri 'self'",
  "form-action 'self'",
  "frame-ancestors 'none'",
].join("; ");

const securityHeaders = [
  { key: "Content-Security-Policy", value: contentSecurityPolicy },
  { key: "X-Frame-Options", value: "DENY" },
  { key: "X-Content-Type-Options", value: "nosniff" },
  { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
];

const nextConfig: NextConfig = {
  output: "standalone",
  reactStrictMode: true,
  async headers() {
    // HTML pages only — the /api/v1 proxy owns its own response headers.
    return [{ source: "/((?!api/).*)", headers: securityHeaders }];
  },
};

export default nextConfig;
