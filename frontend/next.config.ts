import type { NextConfig } from "next";

/**
 * The browser talks to the Go backend through the same-origin route handler
 * at src/app/api/v1/[...path]/route.ts, which reads API_INTERNAL_URL at
 * request time. (A next.config rewrite would freeze the backend URL into the
 * build artifact, breaking the same image across environments.)
 */
const nextConfig: NextConfig = {
  output: "standalone",
  reactStrictMode: true,
};

export default nextConfig;
