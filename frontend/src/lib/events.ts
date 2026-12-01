import { pacificNowNaive, pacificToday } from "./sitetime";

/**
 * Event domain types and pure helpers.
 *
 * These types intentionally mirror the shape of the backend API contract
 * planned in docs/megaplan.md (phase 2). Components receive event data
 * through props, so later phases can swap the demo data source for real
 * API calls without changing the presentation components.
 */

export interface ClubEvent {
  id: string;
  title: string;
  /** ISO 8601 date/time for the start of the event. */
  startsAt: string;
  /** ISO 8601 date/time for the end of the event, when known. */
  endsAt?: string;
  location?: string;
  host?: string;
  hostContact?: string;
  description?: string;
  /** Sanitized HTML rendered from the event Markdown description. */
  descriptionHtml?: string;
  /** Optional banner image URL shown at the top of the event page. */
  bannerImage?: string;
  /** Backend publication state: draft, scheduled, or live. */
  publicationState?: string;
  capacity: number;
  signupCount: number;
}

/** Spots remaining for an event; never negative. */
export function spotsRemaining(event: Pick<ClubEvent, "capacity" | "signupCount">): number {
  return Math.max(0, event.capacity - event.signupCount);
}

/** Whether an event still accepts signups. */
export function hasAvailability(event: Pick<ClubEvent, "capacity" | "signupCount">): boolean {
  return spotsRemaining(event) > 0;
}

/** Human-readable availability line, e.g. "12 of 30 spots filled, 18 left". */
export function availabilityLabel(event: Pick<ClubEvent, "capacity" | "signupCount">): string {
  const remaining = spotsRemaining(event);
  if (remaining === 0) {
    return `Full. All ${event.capacity} spots are filled`;
  }
  return `${event.signupCount} of ${event.capacity} spots filled, ${remaining} left`;
}

/**
 * The soonest upcoming event in the list, or undefined when everything is
 * in the past or the list is empty. Events exactly at `now` still count.
 *
 * `startsAt` is naive Pacific wall-clock, so the comparison is made against
 * the Pacific wall-clock now — string comparison is correct because both are
 * ISO-ordered "YYYY-MM-DDTHH:MM:SS". Comparing as UTC instants (the old
 * behavior) treated every event as hours later than it really was, so a
 * dinner kept showing as "upcoming" well into the evening.
 */
export function nextUpcomingEvent(events: ClubEvent[], now: Date): ClubEvent | undefined {
  const nowNaive = pacificNowNaive(now);
  return events
    .filter((event) => event.startsAt >= nowNaive)
    .sort((a, b) => a.startsAt.localeCompare(b.startsAt))[0];
}

/** Upcoming events sorted soonest-first. */
export function upcomingEvents(events: ClubEvent[], now: Date): ClubEvent[] {
  const nowNaive = pacificNowNaive(now);
  return events
    .filter((event) => event.startsAt >= nowNaive)
    .sort((a, b) => a.startsAt.localeCompare(b.startsAt));
}

/** Events falling on a given calendar day in Pacific wall-clock time. */
export function eventsOnDay(events: ClubEvent[], day: Date): ClubEvent[] {
  const dayString = pacificToday(day);
  return events.filter((event) => event.startsAt.slice(0, 10) === dayString);
}
