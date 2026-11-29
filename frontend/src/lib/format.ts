/**
 * Plain-language date and time formatting. Everything is written for
 * comfortable reading — no ambiguous numeric-only dates.
 */

/** "Tuesday, December 24, 2026" */
export function formatEventDate(iso: string): string {
  return new Date(iso).toLocaleDateString("en-US", {
    weekday: "long",
    month: "long",
    day: "numeric",
    year: "numeric",
  });
}

/** "6:00 PM" */
export function formatEventTime(iso: string): string {
  return new Date(iso).toLocaleTimeString("en-US", {
    hour: "numeric",
    minute: "2-digit",
  });
}

/** "Tue, Dec 24" — compact form for calendar cells and banner chips. */
export function formatShortDate(iso: string): string {
  return new Date(iso).toLocaleDateString("en-US", {
    weekday: "short",
    month: "short",
    day: "numeric",
  });
}

/**
 * Combined date and time line: "Tuesday, December 24, 2026 at 6:00 PM".
 * When an end time is supplied the range reads "6:00 PM to 8:00 PM".
 */
export function formatEventDateTime(isoStart: string, isoEnd?: string): string {
  const date = formatEventDate(isoStart);
  const startTime = formatEventTime(isoStart);
  if (!isoEnd) {
    return `${date} at ${startTime}`;
  }
  return `${date}, ${startTime} to ${formatEventTime(isoEnd)}`;
}
