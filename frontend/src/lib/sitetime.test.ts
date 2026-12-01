import { describe, expect, it } from "vitest";
import { pacificNowNaive, pacificToday } from "./sitetime";

describe("sitetime", () => {
  it("reports the Pacific date, not the UTC date", () => {
    // 2026-12-24 05:00 UTC is still December 23 in Pacific (UTC-8 in winter).
    const now = new Date("2026-12-24T05:00:00Z");
    expect(pacificToday(now)).toBe("2026-12-23");
  });

  it("rolls to the next day at midnight Pacific, not midnight UTC", () => {
    // 2026-12-24 08:00 UTC is exactly midnight Pacific.
    const now = new Date("2026-12-24T08:00:00Z");
    expect(pacificToday(now)).toBe("2026-12-24");
  });

  it("respects daylight time in summer", () => {
    // July is UTC-7: midnight Pacific is 07:00 UTC.
    expect(pacificToday(new Date("2026-07-04T06:59:00Z"))).toBe("2026-07-03");
    expect(pacificToday(new Date("2026-07-04T07:00:00Z"))).toBe("2026-07-04");
  });

  it("produces a naive wall-clock timestamp comparable to event startsAt", () => {
    const naive = pacificNowNaive(new Date("2026-12-24T02:30:00Z"));
    // 02:30 UTC = 18:30 Pacific the previous day.
    expect(naive).toBe("2026-12-23T18:30:00");
  });

  it("never emits hour 24 at midnight", () => {
    const naive = pacificNowNaive(new Date("2026-12-24T08:00:00Z"));
    expect(naive.startsWith("2026-12-24T00:00:00")).toBe(true);
  });
});
