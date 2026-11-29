import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import EventsBanner from "./EventsBanner";
import type { ClubEvent } from "@/lib/events";

const events: ClubEvent[] = [
  {
    id: "one",
    title: "Breakfast social",
    startsAt: "2026-12-24T09:00:00",
    location: "Cafe patio",
    capacity: 20,
    signupCount: 4,
  },
  {
    id: "two",
    title: "Holiday dinner",
    startsAt: "2026-12-25T18:00:00",
    capacity: 40,
    signupCount: 10,
  },
];

describe("EventsBanner", () => {
  it("renders a linked chip per event", () => {
    render(<EventsBanner events={events} />);
    const links = screen.getAllByRole("link");
    expect(links).toHaveLength(2);
    expect((links[0] as HTMLAnchorElement).href).toContain("/events/one");
    expect(screen.getByText("Holiday dinner")).toBeTruthy();
    expect(screen.getByText("Cafe patio")).toBeTruthy();
  });

  it("says when nothing is listed yet", () => {
    render(<EventsBanner events={[]} />);
    expect(screen.getByText(/No upcoming events/)).toBeTruthy();
  });

  it("omits the location line when an event has none", () => {
    render(<EventsBanner events={[{ ...events[1], location: undefined }]} />);
    expect(screen.queryByText("Cafe patio")).toBeNull();
    expect(screen.getByText("Holiday dinner")).toBeTruthy();
  });
});
