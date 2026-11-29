import type { Metadata } from "next";
import Link from "next/link";
import SiteHeader from "@/components/SiteHeader";
import SiteFooter from "@/components/SiteFooter";
import { findDemoEvent } from "@/lib/demo-events";
import { availabilityLabel, hasAvailability } from "@/lib/events";
import { formatEventDateTime } from "@/lib/format";

/**
 * Event-detail placeholder route. In phase 1 the page renders synthetic
 * demonstration events only; unknown ids get an honest not-found shell
 * rather than fabricated content. Banner image, Markdown description, and
 * working sign-up are wired to the backend in later phases.
 */
export default async function EventDetailPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const event = findDemoEvent(id);

  return (
    <>
      <SiteHeader />
      <main className="page-main">
        <p>
          <Link href="/">Back to the homepage</Link>
        </p>
        {event ? (
          <article className="event-detail-card">
            <h1>{event.title}</h1>
            <span className="demo-tag">Demo event</span>
            <ul className="event-facts event-facts-detail">
              <li>
                <span className="fact-label">When:</span>{" "}
                {formatEventDateTime(event.startsAt, event.endsAt)}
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
                <span className="fact-label">Capacity:</span> {event.capacity} people
              </li>
              <li>
                <span className="fact-label">Availability:</span>{" "}
                <span className={hasAvailability(event) ? "availability-open" : "availability-full"}>
                  {availabilityLabel(event)}
                </span>
              </li>
            </ul>
            {event.description ? <p>{event.description}</p> : null}
            <div className="event-detail-actions">
              <button type="button" className="button" disabled>
                Sign up (not yet available)
              </button>
              <p className="signup-placeholder-note">
                Sign-in and event sign-up open in a later phase. When they do, signed-in members
                will reserve seats here for a party of up to 4.
              </p>
            </div>
          </article>
        ) : (
          <div className="event-detail-card">
            <h1>Event not found</h1>
            <p>
              This link does not match a listed event. In this early preview only a handful of
              demonstration events exist; the full event pages arrive with the event database in
              a later phase.
            </p>
            <div className="event-detail-actions">
              <Link href="/calendar" className="button button-secondary">
                Open the calendar
              </Link>
            </div>
          </div>
        )}
      </main>
      <SiteFooter />
    </>
  );
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id } = await params;
  const event = findDemoEvent(id);
  return {
    title: event ? event.title : "Event not found",
    description: event
      ? `${event.title}, a Lets Meet & Eat gathering at Sun City Shadow Hills.`
      : "This event link does not match a listed event.",
  };
}
