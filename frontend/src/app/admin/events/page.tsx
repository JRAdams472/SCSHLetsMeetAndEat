import type { Metadata } from "next";
import Link from "next/link";
import { headers } from "next/headers";
import { fetchAdminEvents, publicationBadge } from "@/lib/api";

export const metadata: Metadata = {
  title: "Manage events",
};

export const dynamic = "force-dynamic";

function formatEventDay(eventDate: string): string {
  const parsed = new Date(`${eventDate}T12:00:00`);
  return parsed.toLocaleDateString("en-US", {
    weekday: "long",
    month: "long",
    day: "numeric",
    year: "numeric",
  });
}

function formatPublishAt(publishAt: string): string {
  const parsed = new Date(publishAt);
  return parsed.toLocaleDateString("en-US", {
    month: "long",
    day: "numeric",
    year: "numeric",
  });
}

/**
 * The full event list with publication state, sign-up counts, and links to
 * edit or view the roster. Ordered soonest-first so the work that matters
 * most is at the top.
 */
export default async function AdminEventsPage() {
  const cookieHeader = (await headers()).get("cookie") ?? "";
  const events = await fetchAdminEvents(cookieHeader);
  const sorted = [...events].sort((a, b) => a.event_date.localeCompare(b.event_date));

  return (
    <>
      <div className="admin-page-heading">
        <div>
          <h1 className="page-title">Events</h1>
          <p>
            Every event appears here — drafts, scheduled events, and events currently visible
            on the site.
          </p>
        </div>
        <Link href="/admin/events/new" className="button button-primary admin-new-button">
          Add a new event
        </Link>
      </div>

      {sorted.length === 0 ? (
        <div className="content-card">
          <p>
            No events exist yet. Press <strong>Add a new event</strong> to create the first
            one — the form walks you through each piece of information.
          </p>
        </div>
      ) : (
        <ul className="admin-event-list">
          {sorted.map((event) => {
            const badge = publicationBadge(event);
            return (
              <li key={event.id} className="content-card admin-event-row">
                <div className="admin-event-row-main">
                  <h2 className="admin-event-title">{event.title}</h2>
                  <p className="admin-event-meta">
                    {formatEventDay(event.event_date)}
                    {event.start_time ? ` at ${event.start_time}` : ""}
                    {event.location ? ` — ${event.location}` : ""}
                  </p>
                  <p className="admin-event-meta">
                    <strong>
                      {event.signup_count} of {event.capacity} seats filled
                    </strong>{" "}
                    <Link href={`/admin/events/${event.id}/signups`}>see the sign-up list</Link>
                  </p>
                  <p className="admin-event-meta">
                    <span className={`publication-badge publication-badge-${badge.tone}`}>
                      {badge.label}
                    </span>
                    {badge.tone === "scheduled" && event.publish_at ? (
                      <span className="admin-schedule-note">
                        {" "}
                        goes live {formatPublishAt(event.publish_at)}
                      </span>
                    ) : null}
                  </p>
                </div>
                <div className="admin-event-row-actions">
                  <Link href={`/admin/events/${event.id}`} className="button button-secondary">
                    Edit this event
                  </Link>
                  <Link href={`/events/${event.id}`} className="admin-view-link">
                    View public page
                  </Link>
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </>
  );
}
