import { describe, expect, it } from "vitest";
import { demoEvents, findDemoEvent, DEMO_CONTENT_LABEL } from "./demo-events";
import { nextUpcomingEvent } from "./events";

describe("demo events data", () => {
  it("labels itself clearly as synthetic", () => {
    expect(DEMO_CONTENT_LABEL.toLowerCase()).toContain("demonstration");
  });

  it("only contains future-dated events so the shell reads sensibly", () => {
    expect(nextUpcomingEvent(demoEvents, new Date())).toBeDefined();
  });

  it("gives every event the confirmed required fields", () => {
    for (const event of demoEvents) {
      expect(event.title.length).toBeGreaterThan(0);
      expect(Number.isNaN(new Date(event.startsAt).getTime())).toBe(false);
      expect(event.capacity).toBeGreaterThan(0);
    }
  });

  it("finds events by id and misses unknown ids", () => {
    expect(findDemoEvent("demo-italian-night")?.title).toContain("Italian");
    expect(findDemoEvent("no-such-event")).toBeUndefined();
  });
});
