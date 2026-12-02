// Durate scritte a mano nel foglio ore (difetti di interazione, seconda ondata): `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import { parseMinutes } from "../src/durate.ts";

test("le forme del server restano", () => {
  assert.equal(parseMinutes(""), 0);
  assert.equal(parseMinutes("1,5"), 90);
  assert.equal(parseMinutes("1.5"), 90);
  assert.equal(parseMinutes("1h30"), 90);
  assert.equal(parseMinutes("1:30"), 90);
  assert.equal(parseMinutes("45m"), 45);
  assert.equal(parseMinutes("2h"), 120);
  assert.equal(parseMinutes("1g"), 480);
});

test("le durate a parole", () => {
  assert.equal(parseMinutes("2 ore"), 120);
  assert.equal(parseMinutes("1 ora"), 60);
  assert.equal(parseMinutes("un'ora"), 60);
  assert.equal(parseMinutes("1 ora e mezza"), 90);
  assert.equal(parseMinutes("1 ora e 30"), 90);
  assert.equal(parseMinutes("2 ore e 15 min"), 135);
  assert.equal(parseMinutes("1,5 ore"), 90);
  assert.equal(parseMinutes("mezz'ora"), 30);
  assert.equal(parseMinutes("45 min"), 45);
  assert.equal(parseMinutes("30 minuti"), 30);
  assert.equal(parseMinutes("2 giorni"), 960);
  assert.equal(parseMinutes("2 hours"), 120);
});

test("ciò che non si capisce resta non valido", () => {
  assert.equal(parseMinutes("tanto"), null);
  assert.equal(parseMinutes("1 ora e 75"), null);
  assert.equal(parseMinutes("1h75"), null);
});
