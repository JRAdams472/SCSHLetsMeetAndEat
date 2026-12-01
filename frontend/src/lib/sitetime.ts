/**
 * The site's civil timezone, hardcoded: the club serves Indio, California
 * and nowhere else. Event dates and times are wall-clock Pacific — a dinner
 * at "6:00 PM" means 6:00 PM in Indio — so "is the event today?" and "has
 * it started?" must be answered in Pacific time too, not UTC (the server's
 * clock) and not whatever timezone a browser happens to be in.
 *
 * Server-side rendering runs in UTC, which put tonight's event into
 * "yesterday" for hours every evening and hid it from the admin dashboard
 * while it was still happening.
 */

const partsFormat = new Intl.DateTimeFormat("en-US", {
  timeZone: "America/Los_Angeles",
  year: "numeric",
  month: "2-digit",
  day: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
  // h23 makes midnight "00" per spec — with the looser hour12:false some
  // engines emit "24", which would corrupt string-ordered comparisons.
  hourCycle: "h23",
});

/** Wall-clock now in Pacific as "YYYY-MM-DDTHH:MM:SS" — naive, no offset. */
export function pacificNowNaive(now: Date = new Date()): string {
  const parts: Record<string, string> = {};
  for (const part of partsFormat.formatToParts(now)) {
    parts[part.type] = part.value;
  }
  return `${parts.year}-${parts.month}-${parts.day}T${parts.hour}:${parts.minute}:${parts.second}`;
}

/** Today's civil date in Pacific as "YYYY-MM-DD". */
export function pacificToday(now: Date = new Date()): string {
  return pacificNowNaive(now).slice(0, 10);
}
