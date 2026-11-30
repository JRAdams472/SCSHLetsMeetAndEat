import type { Metadata } from "next";
import Link from "next/link";
import { headers } from "next/headers";
import SiteHeader from "@/components/SiteHeader";
import SiteFooter from "@/components/SiteFooter";
import SignupPanel from "@/components/SignupPanel";
import { fetchMe, fetchMySignups, fetchPublicEvent } from "@/lib/api";
import { availabilityLabel, hasAvailability } from "@/lib/events";
import { formatEventDateTime } from "@/lib/format";

export const dynamic = "force-dynamic";

export async function generateMetadata({
  params,
}: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id } = await params;
  const event = await fetchPublicEvent(id);
  if (!event) {
    return { title: "Event not found" };
  }
  return {
    title: event.title,
    description: `${event.title} — ${event.location ? `${event.location}, ` : ""}Sun City Shadow Hills. Capacity ${event.capacity}.`,
  };
}

/**
 * Event detail page: the confirmed event template — optional banner image at
 * the top, then Event Title, Event Date, logistics, availability, the
 * Markdown-rendered description (sanitized server-side), and the sign-up
 * panel. Unknown or unpublished events get an honest not-found page.
 */
export default async function EventDetailPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const cookieHeader = (await headers()).get("cookie") ?? "";
  const [event, session, mySignups] = await Promise.all([
    fetchPublicEvent(id),
    fetchMe(cookieHeader),
    fetchMySignups(cookieHeader),
  ]);

  if (!event) {
    return (
      <>
        <SiteHeader />
        <main className="page-main">
          <p>
            <Link href="/">Back to the homepage</Link>
          </p>
          <div className="event-detail-card">
            <h1>Event not found</h1>
            <p>
              This link does not match a listed event. It may have been removed, or it may not
              be open to the public yet.
            </p>
            <div className="event-detail-actions">
              <Link href="/calendar" className="button button-secondary">
                Open the calendar
              </Link>
            </div>
          </div>
        </main>
        <SiteFooter />
      </>
    );
  }

  const numericId = Number(id);
  const activeSignup =
    mySignups.find(
      (signup) => signup.event_id === numericId && signup.status !== "cancelled",
    ) ?? null;
  const spotsRemaining = Math.max(0, event.capacity - event.signupCount);

  return (
    <>
      <SiteHeader />
      <main className="page-main">
        <p>
          <Link href="/">Back to the homepage</Link>
        </p>
        <article className="event-detail-card">
          {event.bannerImage ? (
            // Banner images are member-supplied external URLs with unknown
            // dimensions; a plain responsive img is the honest tool here.
            // eslint-disable-next-line @next/next/no-img-element
            <img className="event-banner-image" src={event.bannerImage} alt="" />
          ) : null}
          <h1>{event.title}</h1>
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
          {event.descriptionHtml ? (
            <div
              className="cms-content event-description"
              dangerouslySetInnerHTML={{ __html: event.descriptionHtml }}
            />
          ) : null}
        </article>

        <SignupPanel
          eventId={id}
          spotsRemaining={spotsRemaining}
          capacity={event.capacity}
          signedIn={session !== null}
          csrfToken={session?.csrfToken ?? null}
          activeSignup={
            activeSignup ? { id: activeSignup.id, partySize: activeSignup.party_size } : null
          }
        />
      </main>
      <SiteFooter />
    </>
  );
}
