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
