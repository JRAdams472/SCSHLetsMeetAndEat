import type { Metadata } from "next";
import Link from "next/link";
import { headers } from "next/headers";
import { fetchAdminEvents, publicationBadge } from "@/lib/api";

export const metadata: Metadata = {
  title: "Dashboard",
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

/**
 * Admin dashboard: the three everyday jobs as big, plainly-labeled actions,
 * plus a short list of what is coming up so nothing needs hunting for.
 */
export default async function AdminDashboard() {
  const cookieHeader = (await headers()).get("cookie") ?? "";
  const events = await fetchAdminEvents(cookieHeader);
  const upcoming = events
    .filter((event) => event.event_date >= new Date().toISOString().slice(0, 10))
    .sort((a, b) => a.event_date.localeCompare(b.event_date))
    .slice(0, 5);

  return (
    <>
      <h1 className="page-title">Site administration</h1>
      <p className="admin-intro">
        Everything on this page is safe to explore. Nothing changes until you press a save
        button, and every form explains itself as you go.
      </p>

      <div className="admin-actions">
        <Link href="/admin/events/new" className="admin-action-card">
          <span className="admin-action-title">Add a new event</span>
          <span className="admin-action-copy">
            Create a dinner, outing, or gathering with its date, details, and sign-up limit.
          </span>
        </Link>
        <Link href="/admin/events" className="admin-action-card">
          <span className="admin-action-title">Manage events</span>
          <span className="admin-action-copy">
            Edit events, see who is signed up, publish or unpublish them.
          </span>
        </Link>
        <Link href="/admin/pages" className="admin-action-card">
          <span className="admin-action-title">Edit page text</span>
          <span className="admin-action-copy">
            Change the words on the homepage and other pages of the site.
          </span>
        </Link>
        <Link href="/admin/users" className="admin-action-card">
          <span className="admin-action-title">Manage members</span>
          <span className="admin-action-copy">
            See registered members and disable accounts when needed.
          </span>
        </Link>
      </div>

      <section aria-labelledby="admin-upcoming-heading">
        <h2 id="admin-upcoming-heading" className="section-title">
          Upcoming events at a glance
        </h2>
        {upcoming.length === 0 ? (
          <div className="content-card">
            <p>
              There are no upcoming events yet. Use <strong>Add a new event</strong> above to
              create the first one.
            </p>
          </div>
        ) : (
          <ul className="admin-glance-list">
            {upcoming.map((event) => {
              const badge = publicationBadge(event);
              return (
                <li key={event.id} className="admin-glance-item">
                  <div>
                    <Link href={`/admin/events/${event.id}`} className="admin-glance-title">
                      {event.title}
                    </Link>
                    <p className="admin-glance-meta">
                      {formatEventDay(event.event_date)} — {event.signup_count} of{" "}
                      {event.capacity} seats filled
                    </p>
                  </div>
                  <span className={`publication-badge publication-badge-${badge.tone}`}>
                    {badge.label}
                  </span>
                </li>
              );
            })}
          </ul>
        )}
      </section>
    </>
  );
}
