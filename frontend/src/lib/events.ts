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
 */
export function nextUpcomingEvent(events: ClubEvent[], now: Date): ClubEvent | undefined {
  return events
    .filter((event) => new Date(event.startsAt).getTime() >= now.getTime())
    .sort((a, b) => new Date(a.startsAt).getTime() - new Date(b.startsAt).getTime())[0];
}

/** Upcoming events sorted soonest-first. */
export function upcomingEvents(events: ClubEvent[], now: Date): ClubEvent[] {
  return events
    .filter((event) => new Date(event.startsAt).getTime() >= now.getTime())
    .sort((a, b) => new Date(a.startsAt).getTime() - new Date(b.startsAt).getTime());
}

/** Events falling on a given calendar day (local time). */
export function eventsOnDay(events: ClubEvent[], day: Date): ClubEvent[] {
  return events.filter((event) => {
    const start = new Date(event.startsAt);
    return (
      start.getFullYear() === day.getFullYear() &&
      start.getMonth() === day.getMonth() &&
      start.getDate() === day.getDate()
    );
  });
}
