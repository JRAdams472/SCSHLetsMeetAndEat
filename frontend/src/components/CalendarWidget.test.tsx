import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import CalendarWidget from "./CalendarWidget";
import type { ClubEvent } from "@/lib/events";

// December 2026 — the demo event lands mid-month.
const today = new Date("2026-12-10T12:00:00");
const events: ClubEvent[] = [
  {
    id: "mid-month",
    title: "Taco Tuesday potluck",
    startsAt: "2026-12-15T17:30:00",
    location: "Santa Rosa clubhouse",
    capacity: 24,
    signupCount: 6,
  },
];

function renderWidget() {
  return render(
    <CalendarWidget events={events} year={2026} month={11} today={today} headingId="test-heading" />,
  );
}

describe("CalendarWidget", () => {
  it("labels the month and year", () => {
    renderWidget();
    expect(screen.getByRole("heading", { name: "December 2026" })).toBeTruthy();
  });

  it("renders a 7-column grid with weekday headers", () => {
    renderWidget();
    expect(screen.getByText("Sun")).toBeTruthy();
    expect(screen.getByText("Sat")).toBeTruthy();
  });

  it("places event pills linking to event pages", () => {
    const { container } = renderWidget();
    const pill = container.querySelector(".calendar-event-pill") as HTMLAnchorElement;
    expect(pill).toBeTruthy();
    expect(pill.href).toContain("/events/mid-month");
    expect(pill.textContent).toBe("Taco Tuesday potluck");
  });

  it("marks today's cell", () => {
    const { container } = renderWidget();
    expect(container.querySelector(".calendar-cell-today")).toBeTruthy();
  });

  it("shows a readable list fallback with event details for phones", () => {
    renderWidget();
    const list = screen.getByLabelText("Event list for December 2026");
    expect(list.textContent).toContain("Taco Tuesday potluck");
    expect(list.textContent).toContain("Santa Rosa clubhouse");
  });

  it("says when a month has no events", () => {
    render(
      <CalendarWidget events={[]} year={2026} month={11} today={today} headingId="empty-heading" />,
    );
    expect(screen.getByText(/No events are listed this month yet/)).toBeTruthy();
  });

  it("links to the full calendar page", () => {
    renderWidget();
    const link = screen.getByRole("link", { name: /Open the full calendar/ });
    expect((link as HTMLAnchorElement).href).toContain("/calendar");
  });
  it("can hide the full-calendar link when already on that page", () => {
    render(
      <CalendarWidget
        events={events}
        year={2026}
        month={11}
        today={today}
        headingId="test-heading"
        showFullCalendarLink={false}
      />,
    );
    expect(screen.queryByRole("link", { name: /Open the full calendar/ })).toBeNull();
  });
});
