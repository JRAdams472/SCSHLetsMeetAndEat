import { describe, expect, it } from "vitest";
import nextConfig from "../../next.config";

/**
 * F10 clickjacking and CSP regression: every HTML page must carry
 * frame-ancestors 'none', X-Frame-Options DENY, and the enforced CSP.
 */
describe("security headers (finding F10, CSP)", () => {
  async function headersFor(): Promise<Record<string, string>> {
    const groups = await nextConfig.headers!();
    const html = groups.find((g) => g.source.includes("(?!api/)"));
    if (!html) throw new Error("no HTML header group configured");
    return Object.fromEntries(html.headers.map((h) => [h.key, h.value]));
  }

  it("denies framing at both layers", async () => {
    const headers = await headersFor();
    expect(headers["X-Frame-Options"]).toBe("DENY");
    expect(headers["Content-Security-Policy"]).toContain("frame-ancestors 'none'");
  });

  it("enforces the core CSP directives", async () => {
    const csp = (await headersFor())["Content-Security-Policy"];
    for (const directive of [
      "default-src 'self'",
      "img-src 'self' data:",
      "object-src 'none'",
      "base-uri 'self'",
      "form-action 'self'",
    ]) {
      expect(csp).toContain(directive);
    }
  });

  it("carries nosniff and a referrer policy", async () => {
    const headers = await headersFor();
    expect(headers["X-Content-Type-Options"]).toBe("nosniff");
    expect(headers["Referrer-Policy"]).toBeDefined();
  });
});
