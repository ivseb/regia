import { test } from "node:test";
import assert from "node:assert/strict";
import {
  dateOf,
  hhmm,
  instant,
  minutesBetween,
  mondayOf,
  periodOf,
  placeDay,
  shift,
  startMinutes,
  weekHours,
  weekOfMonth,
  ymd,
} from "../src/pages/committees/calendar/calendarModel.ts";

const at = (id: string, time: string, minutes: number | null) => ({
  id,
  scheduled_at: instant("2027-01-05", Number(time.slice(0, 2)) * 60 + Number(time.slice(3))),
  duration_minutes: minutes,
});

test("overlapping sessions sit side by side, the others take the whole width", () => {
  const placed = placeDay([at("c", "11:00", 60), at("a", "09:00", 90), at("b", "10:00", 60), at("d", "15:00", null)]);
  assert.deepEqual(
    placed.map((p) => [p.session.id, p.lane, p.lanes, p.minutes]),
    [
      ["a", 0, 2, 90],
      ["b", 1, 2, 60],
      ["c", 0, 1, 60],
      ["d", 0, 1, 60],
    ],
  );
});

test("the week grows to show early and late sessions", () => {
  assert.deepEqual(weekHours([]), [8, 19]);
  assert.deepEqual(weekHours([at("a", "07:30", 60), at("b", "20:00", 90)]), [7, 22]);
  assert.deepEqual(weekHours([at("a", "23:00", 180)]), [8, 24]);
});

test("duration between two times", () => {
  assert.equal(minutesBetween("10:00", "11:30"), 90);
  assert.equal(minutesBetween("22:00", "01:00"), 180); // dopo mezzanotte
  assert.equal(minutesBetween("10:00", "09:00"), null); // 23 ore: un errore di battitura
  assert.equal(minutesBetween("10:00", "10:00"), null);
  assert.equal(minutesBetween("", "10:00"), null);
  assert.equal(hhmm(22 * 60 + 180), "01:00");
});

test("a local day and time survive the change to summer time", () => {
  const iso = instant("2027-03-28", 10 * 60);
  assert.equal(startMinutes(iso), 10 * 60);
  assert.equal(ymd(new Date(iso)), "2027-03-28");
});

test("periods read for each view", () => {
  const today = dateOf("2027-01-20");
  assert.deepEqual(periodOf("month", today, today), { from: "2027-01-01", to: "2027-02-01" });
  assert.deepEqual(periodOf("week", today, today), { from: "2027-01-18", to: "2027-01-25" });
  assert.deepEqual(periodOf("list", today, today), { from: "2027-01-01" });
  assert.deepEqual(periodOf("list", shift("list", today, -1), today), { from: "2026-12-01", to: "2027-01-01" });
  assert.equal(ymd(mondayOf(dateOf("2027-01-24"))), "2027-01-18"); // domenica
  assert.equal(ymd(shift("month", dateOf("2027-01-31"), 1)), "2027-02-01");
});

test("position of the day in the month", () => {
  assert.equal(weekOfMonth("2027-01-05"), 1);
  assert.equal(weekOfMonth("2027-01-29"), 5);
});
