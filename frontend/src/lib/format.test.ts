import { describe, expect, it } from "vitest";
import { formatEventDate, formatEventDateTime, formatEventTime, formatShortDate } from "./format";

// Local midday timestamps keep the assertions independent of the test
// runner's time zone.
const start = "2026-12-24T18:00:00";
const end = "2026-12-24T20:30:00";

// ICU versions differ on the space before AM/PM (plain vs. narrow no-break
// space), so time assertions normalize whitespace.
function normalize(value: string): string {
  return value.replace(/\s/g, " ");
}

describe("formatEventDate", () => {
  it("writes the full weekday, month, day, and year", () => {
    expect(formatEventDate(start)).toBe("Thursday, December 24, 2026");
  });
});

describe("formatEventTime", () => {
  it("writes a 12-hour time", () => {
    expect(normalize(formatEventTime(start))).toBe("6:00 PM");
  });
});

describe("formatShortDate", () => {
  it("writes a compact readable date", () => {
    expect(formatShortDate(start)).toBe("Thu, Dec 24");
  });
});

describe("formatEventDateTime", () => {
  it("joins date and time with 'at' when no end time exists", () => {
    expect(normalize(formatEventDateTime(start))).toBe("Thursday, December 24, 2026 at 6:00 PM");
  });

  it("writes a time range when an end time is supplied", () => {
    expect(normalize(formatEventDateTime(start, end))).toBe("Thursday, December 24, 2026, 6:00 PM to 8:30 PM");
  });
});
