import Link from "next/link";
import type { ClubEvent } from "@/lib/events";
import { eventsOnDay } from "@/lib/events";
import { buildMonthGrid, monthLabel } from "@/lib/calendar";
import { formatEventDate, formatEventTime } from "@/lib/format";

const WEEKDAYS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];

/**
 * Month-grid calendar with event pills. On narrow phone screens the grid
 * swaps for a plain readable list — calendar cells must stay legible, and
 * a list beats cramped cells.
 *
 * Rendering is deterministic for a given `today`, which keeps the widget
 * straightforward to test and easy to rewire to API data later.
 */
export default function CalendarWidget({
  events,
  year,
  month,
  today,
  headingId,
  showFullCalendarLink = true,
}: {
  events: ClubEvent[];
  year: number;
  month: number;
  today: Date;
  headingId?: string;
  showFullCalendarLink?: boolean;
}) {
  const cells = buildMonthGrid(year, month);

  const eventsThisMonth = events.filter((event) => {
    const start = new Date(event.startsAt);
    return start.getFullYear() === year && start.getMonth() === month;
  });

  return (
    <div className="calendar-card" aria-labelledby={headingId}>
      <div className="calendar-heading">
        <h3 id={headingId}>{monthLabel(year, month)}</h3>
        {showFullCalendarLink ? <Link href="/calendar">Open the full calendar</Link> : null}
      </div>

      <div className="calendar-grid" role="grid" aria-label={`Events in ${monthLabel(year, month)}`}>
        {WEEKDAYS.map((day) => (
          <div key={day} className="calendar-weekday" role="columnheader">
            {day}
          </div>
        ))}
        {cells.map((cell) => {
          const dayEvents = eventsOnDay(events, cell.date);
          const isToday =
            cell.date.getFullYear() === today.getFullYear() &&
            cell.date.getMonth() === today.getMonth() &&
            cell.date.getDate() === today.getDate();
          const classes = [
            "calendar-cell",
            cell.inCurrentMonth ? "" : "calendar-cell-outside",
            isToday ? "calendar-cell-today" : "",
          ]
            .filter(Boolean)
            .join(" ");
          return (
            <div key={cell.date.toISOString()} className={classes} role="gridcell">
              <span className="calendar-day-number">{cell.date.getDate()}</span>
              {dayEvents.map((event) => (
                <Link key={event.id} href={`/events/${event.id}`} className="calendar-event-pill">
                  {event.title}
                </Link>
              ))}
            </div>
          );
        })}
      </div>

      <ul className="calendar-list" aria-label={`Event list for ${monthLabel(year, month)}`}>
        {eventsThisMonth.length === 0 ? (
          <li>No events are listed this month yet.</li>
        ) : (
          eventsThisMonth.map((event) => (
            <li key={event.id}>
              <span className="calendar-list-date">
                {formatEventDate(event.startsAt)} at {formatEventTime(event.startsAt)}
              </span>
              {": "}
              <Link href={`/events/${event.id}`}>{event.title}</Link>
              {event.location ? ` at ${event.location}` : ""}
            </li>
          ))
        )}
      </ul>
    </div>
  );
}
