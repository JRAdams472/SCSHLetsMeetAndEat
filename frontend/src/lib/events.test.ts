import { describe, expect, it } from "vitest";
import {
  availabilityLabel,
  eventsOnDay,
  hasAvailability,
  nextUpcomingEvent,
  spotsRemaining,
  upcomingEvents,
  type ClubEvent,
} from "./events";

function makeEvent(overrides: Partial<ClubEvent>): ClubEvent {
  return {
    id: "e1",
    title: "Test event",
    startsAt: "2026-12-10T18:00:00",
    capacity: 20,
    signupCount: 5,
    ...overrides,
  };
}

describe("spotsRemaining", () => {
  it("subtracts signups from capacity", () => {
    expect(spotsRemaining(makeEvent({ capacity: 20, signupCount: 5 }))).toBe(15);
  });

  it("never goes negative when over capacity", () => {
    expect(spotsRemaining(makeEvent({ capacity: 10, signupCount: 14 }))).toBe(0);
  });
});

describe("hasAvailability", () => {
  it("is true when spots remain", () => {
    expect(hasAvailability(makeEvent({ capacity: 4, signupCount: 3 }))).toBe(true);
  });

  it("is false at capacity", () => {
    expect(hasAvailability(makeEvent({ capacity: 4, signupCount: 4 }))).toBe(false);
  });
});

describe("availabilityLabel", () => {
  it("describes open events with counts", () => {
    expect(availabilityLabel(makeEvent({ capacity: 30, signupCount: 12 }))).toBe(
      "12 of 30 spots filled, 18 left",
    );
  });

  it("describes full events plainly", () => {
    expect(availabilityLabel(makeEvent({ capacity: 8, signupCount: 8 }))).toBe(
      "Full. All 8 spots are filled",
    );
  });
});

describe("nextUpcomingEvent", () => {
  const now = new Date("2026-12-01T12:00:00");

  it("picks the soonest future event", () => {
    const later = makeEvent({ id: "later", startsAt: "2026-12-20T18:00:00" });
    const sooner = makeEvent({ id: "sooner", startsAt: "2026-12-05T18:00:00" });
    expect(nextUpcomingEvent([later, sooner], now)?.id).toBe("sooner");
  });

  it("ignores past events", () => {
    const past = makeEvent({ id: "past", startsAt: "2026-11-01T18:00:00" });
    expect(nextUpcomingEvent([past], now)).toBeUndefined();
  });

  it("returns undefined for an empty list", () => {
    expect(nextUpcomingEvent([], now)).toBeUndefined();
  });
});

describe("upcomingEvents", () => {
  it("returns future events sorted soonest first", () => {
    const now = new Date("2026-12-01T12:00:00");
    const a = makeEvent({ id: "a", startsAt: "2026-12-20T18:00:00" });
    const b = makeEvent({ id: "b", startsAt: "2026-12-05T18:00:00" });
    const c = makeEvent({ id: "c", startsAt: "2026-11-20T18:00:00" });
    expect(upcomingEvents([a, b, c], now).map((e) => e.id)).toEqual(["b", "a"]);
  });
});

describe("eventsOnDay", () => {
  it("matches events on the same calendar day", () => {
    const event = makeEvent({ startsAt: "2026-12-10T18:00:00" });
    const target = new Date("2026-12-10T08:00:00");
    const other = new Date("2026-12-11T08:00:00");
    expect(eventsOnDay([event], target)).toHaveLength(1);
    expect(eventsOnDay([event], other)).toHaveLength(0);
  });
});

describe("Pacific wall-clock comparisons", () => {
  // Regression: comparisons used to run as UTC instants, so an event stayed
  // "upcoming" for hours after it started and vanished from the admin
  // dashboard while it was still happening.

  it("an event happening right now in Pacific is not upcoming anymore once it starts", () => {
    // Event at 18:00 Pacific on Dec 23. Now is 18:30 Pacific = Dec 24 02:30 UTC.
    const event = makeEvent({ startsAt: "2026-12-23T18:00:00" });
    const now = new Date("2026-12-24T02:30:00Z");
    expect(nextUpcomingEvent([event], now)).toBeUndefined();
  });

  it("an event later this evening Pacific still counts as upcoming in the afternoon", () => {
    // Now is 14:00 Pacific Dec 23 (= 22:00 UTC); the 18:00 dinner is upcoming.
    const event = makeEvent({ startsAt: "2026-12-23T18:00:00" });
    const now = new Date("2026-12-23T22:00:00Z");
    expect(nextUpcomingEvent([event], now)?.id).toBe("e1");
  });

  it("tomorrow's event is upcoming even after midnight UTC but before midnight Pacific", () => {
    // Dec 24 05:00 UTC is still Dec 23 21:00 Pacific — tomorrow's dinner upcoming.
    const event = makeEvent({ startsAt: "2026-12-24T18:00:00" });
    const now = new Date("2026-12-24T05:00:00Z");
    expect(upcomingEvents([event], now)).toHaveLength(1);
  });

  it("eventsOnDay matches the Pacific civil date regardless of UTC rollover", () => {
    const event = makeEvent({ startsAt: "2026-12-23T18:00:00" });
    // This instant is Dec 24 in UTC but still Dec 23 in Pacific.
    const sameEveningPacific = new Date("2026-12-24T05:30:00Z");
    expect(eventsOnDay([event], sameEveningPacific)).toHaveLength(1);
  });
});
