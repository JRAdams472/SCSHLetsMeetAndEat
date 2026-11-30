import { describe, expect, it } from "vitest";
import { friendlyContentName, KNOWN_CONTENT_KEYS } from "./content-keys";

describe("friendlyContentName", () => {
  it("returns the friendly name for the homepage about block", () => {
    const friendly = friendlyContentName("home.about");
    expect(friendly.title).toBe("Homepage welcome text");
    expect(friendly.description).toMatch(/homepage/i);
  });

  it("humanizes unknown keys instead of showing raw identifiers", () => {
    const friendly = friendlyContentName("events.signup-help");
    expect(friendly.title).not.toContain("_");
    expect(friendly.title).not.toContain(".");
    expect(friendly.title.charAt(0)).toBe(friendly.title.charAt(0).toUpperCase());
  });

  it("lists the homepage block among known keys", () => {
    expect(KNOWN_CONTENT_KEYS).toContain("home.about");
  });
});
