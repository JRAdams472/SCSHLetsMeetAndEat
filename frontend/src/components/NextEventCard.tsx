import Link from "next/link";
import type { ClubEvent } from "@/lib/events";
import { availabilityLabel, hasAvailability } from "@/lib/events";
import { formatEventDateTime } from "@/lib/format";

/**
 * Highlighted next upcoming event: what it is, when, where, how many spots,
 * and the path to join — the Event Facts First rule from DESIGN.md.
 */
export default function NextEventCard({ event }: { event: ClubEvent }) {
  const open = hasAvailability(event);

  return (
    <article className="next-event-card">
      <h3>
        <Link href={`/events/${event.id}`}>{event.title}</Link>
      </h3>
      <ul className="event-facts">
        <li>
          <span className="fact-label">When:</span> {formatEventDateTime(event.startsAt, event.endsAt)}
        </li>
        {event.location ? (
          <li>
            <span className="fact-label">Where:</span> {event.location}
          </li>
        ) : null}
        {event.host ? (
          <li>
            <span className="fact-label">Hosted by:</span> {event.host}
          </li>
        ) : null}
        <li>
          <span className="fact-label">Availability:</span>{" "}
          <span className={open ? "availability-open" : "availability-full"}>
            {availabilityLabel(event)}
          </span>
        </li>
      </ul>
      <div className="event-detail-actions">
        <Link href={`/events/${event.id}`} className="button button-primary">
          {open ? "See details and sign up" : "See event details"}
        </Link>
      </div>
    </article>
  );
}
