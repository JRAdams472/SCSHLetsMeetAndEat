/**
 * Pure calendar-grid math shared by the homepage calendar widget and the
 * full calendar page. Weeks start on Sunday, matching common US community
 * calendars.
 */

export interface CalendarCell {
  date: Date;
  /** True when the cell belongs to the displayed month. */
  inCurrentMonth: boolean;
}

/** Number of days in a month (month is 0-based). */
export function daysInMonth(year: number, month: number): number {
  return new Date(year, month + 1, 0).getDate();
}

/**
 * Build the cells of a month grid: full weeks covering the month, padded
 * with trailing days of the previous month and leading days of the next.
 * Always returns whole weeks (7-cell rows), between 28 and 42 cells.
 */
export function buildMonthGrid(year: number, month: number): CalendarCell[] {
  const firstOfMonth = new Date(year, month, 1);
  const startOffset = firstOfMonth.getDay();
  const cells: CalendarCell[] = [];

  // Leading days from the previous month.
  for (let i = startOffset; i > 0; i -= 1) {
    cells.push({ date: new Date(year, month, 1 - i), inCurrentMonth: false });
  }

  // Days of the current month.
  const total = daysInMonth(year, month);
  for (let day = 1; day <= total; day += 1) {
    cells.push({ date: new Date(year, month, day), inCurrentMonth: true });
  }

  // Trailing days from the next month to complete the final week.
  while (cells.length % 7 !== 0) {
    const last = cells[cells.length - 1].date;
    cells.push({
      date: new Date(last.getFullYear(), last.getMonth(), last.getDate() + 1),
      inCurrentMonth: false,
    });
  }

  return cells;
}

/** Month and year label such as "December 2026". */
export function monthLabel(year: number, month: number): string {
  return new Date(year, month, 1).toLocaleDateString("en-US", {
    month: "long",
    year: "numeric",
  });
}

/** Previous month as [year, month], handling January correctly. */
export function previousMonth(year: number, month: number): [number, number] {
  return month === 0 ? [year - 1, 11] : [year, month - 1];
}

/** Next month as [year, month], handling December correctly. */
export function nextMonth(year: number, month: number): [number, number] {
  return month === 11 ? [year + 1, 0] : [year, month + 1];
}
