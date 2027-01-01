import assert from "node:assert/strict";
import { test } from "node:test";
import { decidedAfter, itemNames, minutesBasis, undecided } from "../src/pages/committees/minutesModel.ts";

const items = [
  { key: "DEM-1", title: "Casse", outcome: "approved", decided_at: "2027-01-06T10:50:00.123456Z" },
  { key: "DEM-2", title: "Portale", outcome: "rejected", decided_at: "2027-01-06T11:30:00Z" },
  { key: "DEM-3", title: "Archivio", outcome: null, decided_at: null },
];

test("the decisions taken after the saved draft are the ones it may miss", () => {
  const late = decidedAfter(items, minutesBasis(null, "2027-01-06T11:00:00Z"));
  assert.equal(itemNames(late), "DEM-2 Portale");
});

test("a draft generated on screen after the last decision misses nothing, whatever was saved before", () => {
  assert.deepEqual(decidedAfter(items, minutesBasis("2027-01-06T11:31:00Z", "2027-01-06T11:00:00Z")), []);
});

test("nothing is claimed when the age of the draft is unknown", () => {
  assert.deepEqual(decidedAfter(items, minutesBasis(null, undefined)), []);
  assert.equal(itemNames(undecided(items)), "DEM-3 Archivio");
});
