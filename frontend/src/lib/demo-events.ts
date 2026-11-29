import type { ClubEvent } from "./events";

/**
 * SYNTHETIC DEMONSTRATION DATA — not real events.
 *
 * Phase 1 has no backend, so these events exist only to show the visual
 * shell. Dates are generated relative to "today" so the shell always reads
 * sensibly. Phase 2 replaces this module with calls to the Go API; the
 * ClubEvent shape already matches the planned contract.
 */

function daysFromNow(days: number, hour: number, minute = 0): string {
  const date = new Date();
  date.setDate(date.getDate() + days);
  date.setHours(hour, minute, 0, 0);
  return date.toISOString();
}

export const DEMO_CONTENT_LABEL = "Demonstration content";

export const demoEvents: ClubEvent[] = [
  {
    id: "demo-italian-night",
    title: "Italian Night at the clubhouse",
    startsAt: daysFromNow(4, 18),
    endsAt: daysFromNow(4, 20),
    location: "Montecito Clubhouse, main dining room",
    host: "Lets Meet & Eat club",
    description:
      "A relaxed Italian dinner with neighbors. Pasta, salad, and dessert. This entry is synthetic demonstration content for the phase 1 shell.",
    capacity: 30,
    signupCount: 12,
  },
  {
    id: "demo-breakfast-social",
    title: "Saturday breakfast social",
    startsAt: daysFromNow(7, 9),
    endsAt: daysFromNow(7, 11),
    location: "Shadow Hills cafe patio",
    host: "Lets Meet & Eat club",
    description:
      "Coffee and breakfast outdoors, weather permitting. This entry is synthetic demonstration content for the phase 1 shell.",
    capacity: 20,
    signupCount: 20,
  },
  {
    id: "demo-taco-tuesday",
    title: "Taco Tuesday potluck",
    startsAt: daysFromNow(11, 17, 30),
    endsAt: daysFromNow(11, 19, 30),
    location: "Santa Rosa clubhouse kitchen",
    host: "Lets Meet & Eat club",
    description:
      "Bring a filling, topping, or dessert to share. This entry is synthetic demonstration content for the phase 1 shell.",
    capacity: 24,
    signupCount: 6,
  },
  {
    id: "demo-holiday-dinner",
    title: "Holiday dinner and dessert table",
    startsAt: daysFromNow(18, 18),
    endsAt: daysFromNow(18, 21),
    location: "Montecito Clubhouse, ballroom",
    host: "Lets Meet & Eat club",
    description:
      "A festive evening meal to close out the year. This entry is synthetic demonstration content for the phase 1 shell.",
    capacity: 60,
    signupCount: 15,
  },
];

export function findDemoEvent(id: string): ClubEvent | undefined {
  return demoEvents.find((event) => event.id === id);
}
