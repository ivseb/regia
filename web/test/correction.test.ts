// Il motivo di una correzione: chi lo chiede riceve ciò che cambia e il motivo già scritto nel modulo.
import { test } from "node:test";
import assert from "node:assert/strict";
import { askCorrection, setCorrectionAsker, type CorrectionAsk } from "../src/lib/correction.ts";

test("senza dialogo non si corregge niente", async () => {
  setCorrectionAsker(null);
  assert.equal(await askCorrection({ key: "DEM-1" }, {}), null);
});

test("il dialogo riceve i cambiamenti e il motivo già scritto", async () => {
  let seen: CorrectionAsk | undefined;
  setCorrectionAsker(async (a) => ((seen = a), "errore di inserimento"));
  const change = { key: "unit", name: "Unità", kind: "unit", from: { value: "a" }, to: { value: "b" } };
  const got = await askCorrection({ key: "DEM-1", phase: "Analisi", changes: [change] }, { reason: "già scritto" });
  assert.equal(got, "errore di inserimento");
  assert.deepEqual(seen, { key: "DEM-1", phase: "Analisi", changes: [change], told: [], reason: "già scritto" });
  setCorrectionAsker(null);
});
