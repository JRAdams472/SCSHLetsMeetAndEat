import type { Metadata } from "next";
import Link from "next/link";
import SiteHeader from "@/components/SiteHeader";
import SiteFooter from "@/components/SiteFooter";
import CalendarWidget from "@/components/CalendarWidget";
import { fetchPublicEvents } from "@/lib/api";
import { monthLabel } from "@/lib/calendar";

export const metadata: Metadata = {
  title: "Event calendar",
  description: "Full calendar of Lets Meet & Eat dining events at Sun City Shadow Hills.",
};

export const dynamic = "force-dynamic";

function parseMonthParam(raw: string | undefined, fallback: Date): { year: number; month: number } {
  if (raw) {
    const match = /^(\d{4})-(\d{2})$/.exec(raw);
    if (match) {
      const year = Number(match[1]);
      const month = Number(match[2]) - 1;
      if (month >= 0 && month <= 11) {
        return { year, month };
      }
    }
  }
  return { year: fallback.getFullYear(), month: fallback.getMonth() };
}

function monthParam(year: number, month: number): string {
  return `${year}-${String(month + 1).padStart(2, "0")}`;
}

/**
 * Full calendar page with month-to-month navigation. Navigation is plain
 * links, so it works without JavaScript and stays predictable.
 */
export default async function CalendarPage({
  searchParams,
}: {
  searchParams: Promise<{ month?: string }>;
}) {
  const { month: rawMonth } = await searchParams;
  const now = new Date();
  const events = await fetchPublicEvents();
  const { year, month } = parseMonthParam(rawMonth, now);

  const prev = new Date(year, month - 1, 1);
  const next = new Date(year, month + 1, 1);

  return (
    <>
      <SiteHeader currentPath="/calendar" />
      <main className="page-main">
        <h1 className="page-title">Event calendar</h1>
        <p>Every planned gathering in one place. Choose an event name to read its details.</p>

        <nav className="calendar-nav" aria-label="Choose a month">
          <Link className="button button-secondary" href={`/calendar?month=${monthParam(prev.getFullYear(), prev.getMonth())}`}>
            ← {monthLabel(prev.getFullYear(), prev.getMonth())}
          </Link>
          <strong className="calendar-nav-current" aria-current="true">
            {monthLabel(year, month)}
          </strong>
          <Link className="button button-secondary" href={`/calendar?month=${monthParam(next.getFullYear(), next.getMonth())}`}>
            {monthLabel(next.getFullYear(), next.getMonth())} →
          </Link>
        </nav>

        <CalendarWidget
          events={events}
          year={year}
          month={month}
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
