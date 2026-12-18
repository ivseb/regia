// Le schede del progetto raggruppate per domanda (P7): ogni vecchia scheda sta in un gruppo, così i vecchi indirizzi
// «?scheda=<scheda>» aprono il gruppo giusto con la scheda giusta.
import { test } from "node:test";
import assert from "node:assert/strict";
import { GRUPPI_PROGETTO, gruppoDi, raggruppa } from "../src/pages/schedeGruppi.ts";

const TUTTE = [
  "panoramica",
  "attivita",
  "valutazioni",
  "requisiti",
  "piano",
  "wp",
  "milestone",
  "stato",
  "approvazioni",
  "documenti",
  "tracciabilita",
  "allegati",
];
const tabs = TUTTE.map((key) => ({ key }));

test("ogni scheda del progetto sta in un solo gruppo", () => {
  const gruppi = raggruppa("project", tabs)!;
  const viste = gruppi.flatMap((g) => g.tabs.map((x) => x.key));
  assert.deepEqual([...viste].sort(), [...TUTTE].sort());
  assert.equal(new Set(viste).size, viste.length);
});

test("i vecchi indirizzi portano al gruppo giusto", () => {
  const gruppi = raggruppa("project", tabs)!;
  const dove = (k: string) => gruppoDi(gruppi, k)?.key;
  assert.equal(dove("documenti"), "avanzamento");
  assert.equal(dove("valutazioni"), "avanzamento");
  assert.equal(dove("approvazioni"), "avanzamento");
  assert.equal(dove("wp"), "piano");
  assert.equal(dove("milestone"), "piano");
  assert.equal(dove("attivita"), "storia");
  assert.equal(dove("stato"), "storia");
});

test("senza una scheda il gruppo sparisce; una scheda sconosciuta finisce nell'ultimo", () => {
  const poche = raggruppa("project", [{ key: "panoramica" }, { key: "attivita" }, { key: "nuova" }])!;
  assert.deepEqual(
    poche.map((g) => g.key),
    ["avanzamento", "storia"],
  );
  assert.equal(gruppoDi(poche, "nuova")?.key, "storia");
});

test("gli altri tipi non si raggruppano", () => {
  assert.equal(raggruppa("business_request", tabs), null);
  assert.equal(GRUPPI_PROGETTO.length, 3);
});
