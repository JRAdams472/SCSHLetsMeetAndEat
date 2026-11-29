import Link from "next/link";
import type { ClubEvent } from "@/lib/events";
import { availabilityLabel, hasAvailability } from "@/lib/events";
import { formatEventDateTime } from "@/lib/format";

/**
 * Highlighted next upcoming event: what it is, when, where, how many spots,
 * and the path to join — the Event Facts First rule from DESIGN.md.
 *
 * The sign-up control is an honest placeholder in phase 1: accounts and
 * signups arrive with the backend in later phases, so the button is
 * disabled and says why.
 */
export default function NextEventCard({
  event,
  showSignupPlaceholder = true,
}: {
  event: ClubEvent;
  showSignupPlaceholder?: boolean;
}) {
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
          See event details
        </Link>
        {showSignupPlaceholder ? (
          <>
            <button type="button" className="button" disabled>
              Sign up (not yet available)
            </button>
            <p className="signup-placeholder-note">
              Sign-in and event sign-up open in a later phase of the project.
            </p>
          </>
        ) : null}
      </div>
    </article>
  );
}
