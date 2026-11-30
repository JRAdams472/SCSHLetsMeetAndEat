import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import NextEventCard from "./NextEventCard";
import type { ClubEvent } from "@/lib/events";

const event: ClubEvent = {
  id: "42",
  title: "Italian Night at the clubhouse",
  startsAt: "2026-12-24T18:00:00",
  endsAt: "2026-12-24T20:00:00",
  location: "Montecito Clubhouse",
  host: "Lets Meet & Eat club",
  capacity: 30,
  signupCount: 12,
};

describe("NextEventCard", () => {
  it("shows the event facts first: title, when, where, host, availability", () => {
    render(<NextEventCard event={event} />);
    expect(screen.getByRole("heading", { name: /Italian Night/ })).toBeTruthy();
    expect(screen.getByText(/When:/)).toBeTruthy();
    expect(screen.getByText(/December 24, 2026/)).toBeTruthy();
    expect(screen.getByText(/Montecito Clubhouse/)).toBeTruthy();
    expect(screen.getByText(/12 of 30 spots filled/)).toBeTruthy();
  });

  it("links to the event detail page with a signup call to action", () => {
    render(<NextEventCard event={event} />);
    const cta = screen.getByRole("link", { name: /See details and sign up/i });
    expect((cta as HTMLAnchorElement).href).toContain("/events/42");
  });

  it("marks full events as full and drops the signup wording", () => {
    render(<NextEventCard event={{ ...event, signupCount: 30 }} />);
    expect(screen.getByText(/Full. All 30 spots are filled/)).toBeTruthy();
    expect(screen.getByRole("link", { name: /See event details/i })).toBeTruthy();
    expect(screen.queryByRole("link", { name: /See details and sign up/i })).toBeNull();
  });

  it("omits optional facts when they are absent", () => {
    render(<NextEventCard event={{ ...event, location: undefined, host: undefined }} />);
    expect(screen.queryByText(/Where:/)).toBeNull();
    expect(screen.queryByText(/Hosted by:/)).toBeNull();
  });
});
