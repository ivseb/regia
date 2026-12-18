// Portale del fornitore e affidamenti (src/fornitoriModel.ts): tempo rimasto in parole, azioni per
// stadio e gravità, date nel giorno locale. `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import { azioniPer, fineProposta, giorno, piuMesi, tempoRimasto, ymd } from "../src/fornitoriModel.ts";

const now = new Date("2026-12-03T12:00:00Z");
const at = (h: number) => new Date(now.getTime() + h * 3_600_000).toISOString();

test("tempo rimasto: ore fino a due giorni, poi giorni interi; scadute al passato", () => {
  assert.deepEqual(tempoRimasto(null, now), { kind: "none" });
  assert.deepEqual(tempoRimasto("non è una data", now), { kind: "none" });
  assert.deepEqual(tempoRimasto(at(0.5), now), { kind: "left", unit: "now", n: 0 });
  assert.deepEqual(tempoRimasto(at(19.5), now), { kind: "left", unit: "hours", n: 19 });
  assert.deepEqual(tempoRimasto(at(47), now), { kind: "left", unit: "hours", n: 47 });
  assert.deepEqual(tempoRimasto(at(4 * 24 + 5), now), { kind: "left", unit: "days", n: 4 });
  assert.deepEqual(tempoRimasto(at(-2), now), { kind: "overdue", unit: "hours", n: 2 });
  assert.deepEqual(tempoRimasto(at(-0.2), now), { kind: "overdue", unit: "now", n: 0 });
  assert.deepEqual(tempoRimasto(at(-73), now), { kind: "overdue", unit: "days", n: 3 });
});

test("azioni: dalla presa in carico alla risoluzione; le critiche non le chiude il fornitore", () => {
  assert.deepEqual(azioniPer("open", "high"), ["take", "start"]);
  assert.deepEqual(azioniPer("taken", "high"), ["start", "resolve"]);
  assert.deepEqual(azioniPer("in_progress", "low"), ["resolve"]);
  assert.deepEqual(azioniPer("in_progress", "critical"), []);
  assert.deepEqual(azioniPer("taken", "critical"), ["start"]);
  assert.deepEqual(azioniPer("resolved", "medium"), []);
});

test("date: giorno locale, sei mesi proposti, al massimo un anno", () => {
  assert.equal(ymd(giorno("2027-06-30")!), "2027-06-30");
  assert.equal(giorno("30/06/2027"), null);
  assert.equal(ymd(piuMesi(new Date(2026, 7, 31), 6)), "2027-02-28");
  assert.deepEqual(fineProposta(new Date(2026, 11, 3)), {
    proposta: "2027-06-03",
    minima: "2026-12-04",
    massima: "2027-12-03",
  });
});
