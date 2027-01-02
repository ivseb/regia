// L'elenco del calendario dei change è in ordine di tempo anche tra date scritte in modi diversi.
import { test } from "node:test";
import assert from "node:assert/strict";
import { byInstant } from "../src/pages/change/agendaOrder.ts";

test("entries follow the instant, not the text of the date", () => {
  const first = { at: "2027-03-02T00:30:00+02:00" }; // 22:30 UTC del primo marzo
  const second = { at: "2027-03-01T23:00:00Z" };
  assert.deepEqual([first, second].sort(byInstant), [first, second]);
  assert.deepEqual([second, first].sort(byInstant), [first, second]);
});
