import type { Metadata } from "next";
import Link from "next/link";
import SiteHeader from "@/components/SiteHeader";
import SiteFooter from "@/components/SiteFooter";
import CalendarWidget from "@/components/CalendarWidget";
import { demoEvents, DEMO_CONTENT_LABEL } from "@/lib/demo-events";
import { nextUpcomingEvent } from "@/lib/events";

export const metadata: Metadata = {
  title: "Event calendar",
  description: "Full calendar of Lets Meet & Eat dining events at Sun City Shadow Hills.",
};

/**
 * Full-calendar placeholder route. Phase 1 shows the current month with
 * synthetic events; month navigation and API-backed events arrive with the
 * backend phases.
 */
export default function CalendarPage() {
  const now = new Date();
  const nextEvent = nextUpcomingEvent(demoEvents, now);
  const calendarAnchor = nextEvent ? new Date(nextEvent.startsAt) : now;

  return (
    <>
      <SiteHeader currentPath="/calendar" />
      <main className="page-main">
        <h1 className="page-title">Event calendar</h1>
        <p>
          Every planned gathering in one place. Choose an event name to read its details.
        </p>
        <div className="demo-note" role="note">
          <strong>Phase 1 preview:</strong> {DEMO_CONTENT_LABEL}. Month-to-month navigation
          arrives when real event data is connected in a later phase.
        </div>
        <CalendarWidget
          events={demoEvents}
          year={calendarAnchor.getFullYear()}
          month={calendarAnchor.getMonth()}
          today={now}
          headingId="calendar-page-heading"
          showFullCalendarLink={false}
        />
        <p className="calendar-back-link">
          <Link href="/">Back to the homepage</Link>
        </p>
      </main>
      <SiteFooter />
    </>
  );
}
