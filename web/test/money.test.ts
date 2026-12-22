// Importi in due sole forme (breve ed esatta): `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import { setLang } from "../src/i18n/core.ts";
import { moneyExact, moneyShort, moneyShortRange } from "../src/lib/money.ts";

// Intl usa lo spazio non separabile prima del simbolo: nei confronti lo si riduce a uno spazio.
const n = (s: string) => s.replace(/[  ]/g, " ");

test("forma breve in italiano: euro interi, k€ senza decimali, M€ con due al massimo", async () => {
  await setLang("it", false);
  assert.equal(moneyShort(null), "—");
  assert.equal(n(moneyShort(85_000)), "850 €");
  assert.equal(n(moneyShort(0)), "0 €");
  assert.equal(n(moneyShort(100_000)), "1 k€");
  assert.equal(n(moneyShort(12_900_000)), "129 k€");
  assert.equal(n(moneyShort(3_500_000)), "35 k€");
  assert.equal(n(moneyShort(99_960_000)), "1 M€", "999,6 k€ si arrotonda al milione");
  assert.equal(n(moneyShort(120_000_000)), "1,2 M€");
  assert.equal(n(moneyShort(107_000_000)), "1,07 M€");
  assert.equal(n(moneyShort(107_400_000)), "1,07 M€");
  assert.equal(n(moneyShort(-12_900_000)), "-129 k€");
});

test("forma esatta in italiano: migliaia raggruppate, centesimi solo se ci sono", async () => {
  await setLang("it", false);
  assert.equal(moneyExact(undefined), "—");
  assert.equal(n(moneyExact(400_000)), "4.000 €");
  assert.equal(n(moneyExact(2_400_000)), "24.000 €");
  assert.equal(n(moneyExact(123_456)), "1.234,56 €");
  assert.equal(n(moneyExact(120_000_000)), "1.200.000 €");
  assert.equal(n(moneyExact(85_000)), "850 €");
  assert.equal(n(moneyExact(12_345, "USD")).includes("123,45"), true);
});

test("intervalli in forma breve", async () => {
  await setLang("it", false);
  assert.equal(n(moneyShortRange(40_000_000, 55_000_000)), "400–550 k€");
  assert.equal(n(moneyShortRange(50_000_000, 50_000_000)), "500 k€");
  assert.equal(n(moneyShortRange(50_000_000, 150_000_000)), "500 k€–1,5 M€");
  assert.equal(moneyShortRange(null, null), "—");
});

test("in inglese stesse regole, separatori della lingua", async () => {
  await setLang("en", false);
  assert.equal(n(moneyShort(120_000_000)).replace(/\s/g, ""), "1.2M€");
  assert.equal(n(moneyShort(12_900_000)).replace(/\s/g, ""), "129k€");
  assert.equal(moneyExact(400_000).replace(/\s/g, ""), "€4,000");
  assert.equal(moneyExact(123_456).replace(/\s/g, ""), "€1,234.56");
  await setLang("it", false);
});
