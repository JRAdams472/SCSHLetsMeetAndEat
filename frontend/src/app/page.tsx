import Link from "next/link";
import SiteHeader from "@/components/SiteHeader";
import SiteFooter from "@/components/SiteFooter";
import EventsBanner from "@/components/EventsBanner";
import NextEventCard from "@/components/NextEventCard";
import CalendarWidget from "@/components/CalendarWidget";
import { fetchContent, fetchPublicEvents } from "@/lib/api";
import { nextUpcomingEvent, upcomingEvents } from "@/lib/events";

export const dynamic = "force-dynamic";

export default async function HomePage() {
  const now = new Date();
  const [events, aboutContent] = await Promise.all([
    fetchPublicEvents(),
    fetchContent("home.about"),
  ]);
  const upcoming = upcomingEvents(events, now);
  const nextEvent = nextUpcomingEvent(events, now);
  const calendarAnchor = nextEvent ? new Date(nextEvent.startsAt) : now;

  return (
    <>
      <SiteHeader currentPath="/" />
      <main className="page-main">
        <h1 className="page-title">Lets Meet &amp; Eat</h1>
        <p>
          Shared meals and friendly gatherings for residents of Sun City Shadow Hills. Find an
          event, see when and where it happens, and save your seat at the table.
        </p>

        <EventsBanner events={upcoming} />

        {nextEvent ? (
          <section aria-label="Next upcoming event">
            <h2>Next gathering</h2>
            <NextEventCard event={nextEvent} />
          </section>
        ) : (
          <section aria-label="Next upcoming event" className="content-card empty-state">
            <h2>Next gathering</h2>
            <p>
              No upcoming events are scheduled right now. New gatherings are added regularly —
              check back soon, or browse the{" "}
              <Link href="/calendar">full calendar</Link>.
            </p>
          </section>
        )}

        <section aria-label="Event calendar">
          <h2>Event calendar</h2>
          <CalendarWidget
            events={events}
            year={calendarAnchor.getFullYear()}
            month={calendarAnchor.getMonth()}
            today={now}
            headingId="home-calendar-heading"
          />
        </section>

        <div className="content-grid">
          <section className="content-card" aria-label="About the club">
            <h2>About the club</h2>
            {aboutContent ? (
              <div
                className="cms-content"
                dangerouslySetInnerHTML={{ __html: aboutContent.content_html }}
              />
            ) : (
              <p>
                Lets Meet &amp; Eat is a social dining club for the Sun City Shadow Hills
                community. Members gather for potlucks, restaurant outings, holiday dinners, and
                casual breakfasts. Every gathering is about good food and good company, organized
                in one simple place.
              </p>
            )}
          </section>
          <aside className="content-card" aria-label="How joining works">
            <h2>How joining works</h2>
            <p>
              Create a free account with your email address, then sign up for events — you can
              bring up to 4 people in your party. Events close automatically when they reach
              capacity, and email reminders go out before each gathering.
            </p>
            <p>
              <Link href="/register">Create an account</Link> or{" "}
              <Link href="/signin">sign in</Link> to get started.
            </p>
          </aside>
        </div>
      </main>
      <SiteFooter />
    </>
  );
}
