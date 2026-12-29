// Le schede del progetto raggruppate per domanda: ogni vecchia scheda sta in un gruppo, così i vecchi indirizzi
// «?tab=<scheda>» aprono il gruppo giusto con la scheda giusta.
import { test } from "node:test";
import assert from "node:assert/strict";
import { GRUPPI_PROGETTO, groupOf, group_by } from "../src/pages/elements/tabGroups.ts";

const TUTTE = [
  "overview",
  "activity",
  "assessments",
  "requirements",
  "plan",
  "wp",
  "milestone",
  "status",
  "approvals",
  "documents",
  "traceability",
  "attachments",
];
const tabs = TUTTE.map((key) => ({ key }));

test("ogni scheda del progetto sta in un solo gruppo", () => {
  const gruppi = group_by("project", tabs)!;
  const viste = gruppi.flatMap((g) => g.tabs.map((x) => x.key));
  assert.deepEqual([...viste].sort(), [...TUTTE].sort());
  assert.equal(new Set(viste).size, viste.length);
});

test("i vecchi indirizzi portano al gruppo giusto", () => {
  const gruppi = group_by("project", tabs)!;
  const dove = (k: string) => groupOf(gruppi, k)?.key;
  assert.equal(dove("documents"), "avanzamento");
  assert.equal(dove("assessments"), "avanzamento");
  assert.equal(dove("approvals"), "avanzamento");
  assert.equal(dove("wp"), "piano");
  assert.equal(dove("milestone"), "piano");
  assert.equal(dove("activity"), "storia");
  assert.equal(dove("status"), "storia");
});

test("senza una scheda il gruppo sparisce; una scheda sconosciuta finisce nell'ultimo", () => {
  const poche = group_by("project", [{ key: "overview" }, { key: "activity" }, { key: "new" }])!;
  assert.deepEqual(
    poche.map((g) => g.key),
    ["avanzamento", "storia"],
  );
  assert.equal(groupOf(poche, "new")?.key, "storia");
});

test("la richiesta ha tre gruppi: che cosa si chiede, l'analisi, che cosa è successo", () => {
  const all = ["summary", "details", "analysis", "assessments", "requirements", "plan", "gate"];
  const later = ["activity", "approvals", "status", "attachments"];
  const groups = group_by(
    "business_request",
    [...all, ...later].map((key) => ({ key })),
  )!;
  assert.deepEqual(
    groups.map((g) => [g.key, g.tabs.map((x) => x.key)]),
    [
      ["richiesta", ["summary"]],
      ["analisi", all.slice(1)],
      ["seguito", later],
    ],
  );
});

test("gli altri tipi non si raggruppano", () => {
  assert.equal(group_by("risk", tabs), null);
  assert.equal(GRUPPI_PROGETTO.length, 3);
});
