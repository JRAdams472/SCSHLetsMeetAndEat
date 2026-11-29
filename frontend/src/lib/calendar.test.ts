import { describe, expect, it } from "vitest";
import { buildMonthGrid, daysInMonth, monthLabel, nextMonth, previousMonth } from "./calendar";

describe("daysInMonth", () => {
  it("handles 31-day months", () => {
    expect(daysInMonth(2026, 11)).toBe(31); // December
  });

  it("handles February in non-leap and leap years", () => {
    expect(daysInMonth(2026, 1)).toBe(28);
    expect(daysInMonth(2028, 1)).toBe(29);
  });
});

describe("buildMonthGrid", () => {
  it("returns whole weeks", () => {
    const cells = buildMonthGrid(2026, 11);
    expect(cells.length % 7).toBe(0);
    expect(cells.length).toBeGreaterThanOrEqual(28);
    expect(cells.length).toBeLessThanOrEqual(42);
  });

  it("contains every day of the month exactly once", () => {
    const cells = buildMonthGrid(2026, 11);
    const inMonth = cells.filter((cell) => cell.inCurrentMonth);
    expect(inMonth).toHaveLength(31);
    expect(inMonth[0].date.getDate()).toBe(1);
    expect(inMonth[30].date.getDate()).toBe(31);
  });

  it("pads leading cells from the previous month", () => {
    // December 2026 starts on a Tuesday, so two leading cells are expected.
    const cells = buildMonthGrid(2026, 11);
    expect(cells[0].inCurrentMonth).toBe(false);
    expect(cells[0].date.getMonth()).toBe(10); // November
    expect(cells[1].date.getDate()).toBe(30);
    expect(cells[2].inCurrentMonth).toBe(true);
  });

  it("pads trailing cells from the next month", () => {
    const cells = buildMonthGrid(2026, 11);
    const last = cells[cells.length - 1];
    expect(last.inCurrentMonth).toBe(false);
    expect(last.date.getMonth()).toBe(0); // January
  });
});

describe("monthLabel", () => {
  it("formats the month and year", () => {
    expect(monthLabel(2026, 11)).toBe("December 2026");
  });
});

describe("previousMonth / nextMonth", () => {
  it("walk backwards across year boundaries", () => {
    expect(previousMonth(2027, 0)).toEqual([2026, 11]);
    expect(previousMonth(2026, 5)).toEqual([2026, 4]);
  });

  it("walk forward across year boundaries", () => {
    expect(nextMonth(2026, 11)).toEqual([2027, 0]);
    expect(nextMonth(2026, 5)).toEqual([2026, 6]);
  });
});
