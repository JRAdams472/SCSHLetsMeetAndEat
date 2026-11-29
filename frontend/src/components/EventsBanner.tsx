import Link from "next/link";
import type { ClubEvent } from "@/lib/events";
import { formatShortDate } from "@/lib/format";

/**
 * Scrolling upcoming-events banner. A horizontal scroll-snap strip: usable
 * with touch, mouse drag, or keyboard focus — no auto-motion, so nothing
 * moves while a reader is reading.
 */
export default function EventsBanner({ events }: { events: ClubEvent[] }) {
  if (events.length === 0) {
    return (
      <section className="events-banner" aria-label="Upcoming events">
        <p>No upcoming events are listed yet.</p>
      </section>
    );
  }

  return (
    <section className="events-banner" aria-label="Upcoming events. Scroll sideways for more">
      <h2>Upcoming events</h2>
      <div className="events-banner-track">
        {events.map((event) => (
          <Link key={event.id} href={`/events/${event.id}`} className="event-chip">
            <span className="event-chip-date">{formatShortDate(event.startsAt)}</span>
            <span className="event-chip-title">{event.title}</span>
            {event.location ? <span className="event-chip-place">{event.location}</span> : null}
          </Link>
        ))}
      </div>
    </section>
  );
}
