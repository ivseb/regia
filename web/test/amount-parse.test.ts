// Importi scritti a mano: «430.000» è quattrocentotrentamila, e ciò che non si capisce non diventa zero.
import { test } from "node:test";
import assert from "node:assert/strict";
import { setLang } from "../src/i18n/core.ts";
import { amountText, parseAmount } from "../src/lib/money.ts";

test("un separatore seguito da tre cifre raggruppa le migliaia", () => {
  assert.equal(parseAmount("430.000"), 43_000_000);
  assert.equal(parseAmount("1.250"), 125_000);
  assert.equal(parseAmount("1.250.000,50"), 125_000_050);
  assert.equal(parseAmount("430,000"), 43_000_000);
  assert.equal(parseAmount("1,250,000.50"), 125_000_050);
});

test("una o due cifre dopo il separatore sono decimali", () => {
  assert.equal(parseAmount("12,5"), 1250);
  assert.equal(parseAmount("12.50"), 1250);
  assert.equal(parseAmount("1234.5"), 123_450);
  assert.equal(parseAmount("0,07"), 7);
});

test("spazi, simbolo e abbreviazioni", () => {
  assert.equal(parseAmount(" 430 000 € "), 43_000_000);
  assert.equal(parseAmount("200mila"), 20_000_000);
  assert.equal(parseAmount("200k"), 20_000_000);
  assert.equal(parseAmount("1,5 mln"), 150_000_000);
  assert.equal(parseAmount("1.000 EUR"), 100_000);
  assert.equal(parseAmount("-250"), -25_000);
  assert.equal(parseAmount("0"), 0);
});

test("ciò che non si capisce non è un importo", () => {
  for (const s of [
    "",
    "  ",
    "duecento",
    "1.2345",
    "12,3,4",
    "1.250,000",
    "1234,567",
    "200milaa",
    "k",
    "--5",
    "1.25.000",
  ])
    assert.equal(parseAmount(s), null, s);
});

test("ciò che si mostra nel campo si rilegge uguale, nelle due lingue", async () => {
  for (const lang of ["it", "en"] as const) {
    await setLang(lang, false);
    for (const cents of [0, 7, 1250, 125_000, 43_000_000, 125_000_050])
      assert.equal(parseAmount(amountText(cents)), cents);
  }
  await setLang("it", false);
  assert.equal(amountText(43_000_000), "430.000");
  assert.equal(amountText(null), "");
});
