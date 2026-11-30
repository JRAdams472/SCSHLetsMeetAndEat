import { describe, expect, it } from "vitest";
import { safeNextPath } from "./redirect";

const ORIGIN = "https://club.example.org";

describe("safeNextPath", () => {
  it("keeps ordinary site-local paths", () => {
    expect(safeNextPath("/admin", ORIGIN)).toBe("/admin");
    expect(safeNextPath("/events/42?signup=yes#details", ORIGIN)).toBe("/events/42?signup=yes#details");
  });

  it("falls back for missing or relative input", () => {
    expect(safeNextPath(undefined, ORIGIN)).toBe("/");
    expect(safeNextPath("", ORIGIN)).toBe("/");
    expect(safeNextPath("events/1", ORIGIN)).toBe("/");
  });

  it("rejects absolute and scheme-relative URLs", () => {
    expect(safeNextPath("https://evil.example/x", ORIGIN)).toBe("/");
    expect(safeNextPath("//evil.example/x", ORIGIN)).toBe("/");
    expect(safeNextPath("javascript:alert(1)", ORIGIN)).toBe("/");
  });

  it("rejects backslash tricks raw and encoded", () => {
    expect(safeNextPath("/\\evil.example", ORIGIN)).toBe("/");
    expect(safeNextPath("/%5Cevil.example", ORIGIN)).toBe("/");
    expect(safeNextPath("/%5cevil.example", ORIGIN)).toBe("/");
  });

  it("rejects control characters raw and encoded", () => {
    expect(safeNextPath("/\tevil.example", ORIGIN)).toBe("/");
    expect(safeNextPath("/%09evil.example", ORIGIN)).toBe("/");
    expect(safeNextPath("/\nevil.example", ORIGIN)).toBe("/");
    expect(safeNextPath("/\revil.example", ORIGIN)).toBe("/");
  });

  it("honours a custom fallback", () => {
    expect(safeNextPath("//evil", ORIGIN, "/calendar")).toBe("/calendar");
  });
});
