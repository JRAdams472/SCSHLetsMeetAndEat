import SiteHeader from "@/components/SiteHeader";
import SiteFooter from "@/components/SiteFooter";
import EventsBanner from "@/components/EventsBanner";
import NextEventCard from "@/components/NextEventCard";
import CalendarWidget from "@/components/CalendarWidget";
import { demoEvents, DEMO_CONTENT_LABEL } from "@/lib/demo-events";
import { nextUpcomingEvent, upcomingEvents } from "@/lib/events";

export default function HomePage() {
  const now = new Date();
  const upcoming = upcomingEvents(demoEvents, now);
  const nextEvent = nextUpcomingEvent(demoEvents, now);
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

        <div className="demo-note" role="note">
          <strong>Phase 1 preview:</strong> {DEMO_CONTENT_LABEL}. The events shown here are
          synthetic examples while the event database is being built; real club events replace
          them in a later phase.
        </div>

        <EventsBanner events={upcoming} />

        {nextEvent ? (
          <section aria-label="Next upcoming event">
            <h2>Next gathering</h2>
            <NextEventCard event={nextEvent} />
          </section>
        ) : null}

        <section aria-label="Event calendar">
          <h2>Event calendar</h2>
          <CalendarWidget
            events={demoEvents}
            year={calendarAnchor.getFullYear()}
            month={calendarAnchor.getMonth()}
            today={now}
            headingId="home-calendar-heading"
          />
        </section>

        <div className="content-grid">
          <section className="content-card" aria-label="About the club">
            <h2>About the club</h2>
            <p>
              Lets Meet &amp; Eat is a social dining club for the Sun City Shadow Hills
              community. Members gather for potlucks, restaurant outings, holiday dinners, and
              casual breakfasts. Every gathering is about good food and good company, organized in one simple place.
            </p>
            <p>
              This area will hold club announcements and editable site content once the content
              management tools arrive in a later phase.
            </p>
          </section>
          <aside className="content-card" aria-label="How joining works">
            <h2>How joining works</h2>
            <p>
              When sign-in opens, residents will create an account with their email address, then
              sign up for events, including up to 4 people in their party. Events close
              automatically when they reach capacity, and email reminders go out before each
              gathering.
            </p>
          </aside>
        </div>
      </main>
      <SiteFooter />
    </>
  );
}
