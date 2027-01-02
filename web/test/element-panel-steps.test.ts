// Le frecce del percorso: che cosa serve per passare e che cosa succede se si toglie o si allenta.
import { test } from "node:test";
import assert from "node:assert/strict";
import type { Definition } from "../src/api";
import { published, rename, type PanelState } from "../src/pages/elementPanel/model.ts";
import {
  alsoAt,
  asksBudget,
  asksReviews,
  needsOf,
  setMode,
  startCounts,
  startsIn,
  stepIndex,
} from "../src/pages/elementPanel/steps.ts";

const def = (): Definition => ({
  phases: [
    { name: "Disegno", category: "todo" },
    { name: "Preparazione", category: "in_progress", max_days: 20 },
    { name: "Lavori", category: "in_progress" },
    { name: "Chiuso", category: "done" },
    { name: "Sospeso", category: "in_progress", off_path: true },
  ],
  initial: "Disegno",
  transitions: [
    { from: ["Disegno"], to: "Preparazione", label: "Prepara" },
    { from: ["Preparazione"], to: "Lavori", label: "Avvia", gates: ["reviews", "budget"] },
    { from: ["Lavori"], to: "Chiuso", label: "Chiudi", gates: ["reviews"] },
    { from: ["Lavori"], to: "Preparazione", label: "Riapri la preparazione" },
    { from: ["Lavori"], to: "Sospeso", label: "Sospendi" },
  ],
  gates: [
    { key: "reviews", name: "Valutazioni chiuse", condition: "-open_mandatory_project_assessments: >0" },
    { key: "budget", name: "Budget", condition: "budget_status: approved", warn: true },
  ],
  rules: [
    { key: "a", name: "a", on: "create", actions: [{ kind: "open_review", type: "size" }] },
    {
      key: "b",
      name: "b",
      on: "enter:Preparazione",
      actions: [{ kind: "open_review", type: "security" }, { kind: "notify" }],
    },
  ],
});

const state = (): PanelState =>
  published(
    def(),
    [
      {
        key: "codice",
        name: "Codice",
        data_type: "string",
        multi: false,
        section: "",
        ordinal: 1,
        required: false,
        required_from: "Lavori",
        editable_until: "",
        settings: {},
        visible: true,
        required_now: false,
      },
    ],
    [],
    [],
  );

const brief = (s: PanelState, b: PanelState, from: string, to: string) =>
  needsOf(s, b, from, to).map((n) => `${n.id}:${n.mode}`);

test("una freccia raccoglie i controlli del passaggio e i dati obbligatori da quella fase", () => {
  const s = state();
  assert.deepEqual(brief(s, state(), "Preparazione", "Lavori"), ["reviews:stop", "budget:warn", "codice:stop"]);
  assert.deepEqual(brief(s, state(), "Disegno", "Preparazione"), []);
});

test("ciò che non serve più resta in elenco finché non è in vigore, e si può rimettere", () => {
  const s = state();
  const base = state();
  const [reviews, , code] = needsOf(s, base, "Preparazione", "Lavori");
  setMode(s, base, "Preparazione", "Lavori", reviews, "off");
  setMode(s, base, "Preparazione", "Lavori", code, "off");
  assert.deepEqual(brief(s, base, "Preparazione", "Lavori"), ["reviews:off", "budget:warn", "codice:off"]);
  // Sull'altra freccia lo stesso controllo resta.
  assert.deepEqual(brief(s, base, "Lavori", "Chiuso"), ["reviews:stop"]);
  for (const n of needsOf(s, base, "Preparazione", "Lavori").filter((x) => x.mode === "off"))
    setMode(s, base, "Preparazione", "Lavori", n, "stop");
  assert.deepEqual(brief(s, base, "Preparazione", "Lavori").sort(), ["budget:warn", "codice:stop", "reviews:stop"]);
});

test("avvisare invece di fermare vale per il controllo, e si dice dove altro cambia", () => {
  const s = state();
  const base = state();
  const reviews = needsOf(s, base, "Preparazione", "Lavori")[0];
  setMode(s, base, "Preparazione", "Lavori", reviews, "warn");
  assert.equal(s.def.gates?.find((g) => g.key === "reviews")?.warn, true);
  assert.deepEqual(brief(s, base, "Lavori", "Chiuso"), ["reviews:warn"]);
  assert.deepEqual(alsoAt(s.def, "reviews", s.def.transitions[1]), ["Chiuso"]);
});

test("un controllo appena scritto e tolto non resta in giro", () => {
  const s = state();
  const base = state();
  s.def.gates!.push({ key: "nuovo", name: "Nuovo", condition: "" });
  s.def.transitions[0].gates = ["nuovo"];
  setMode(s, base, "Disegno", "Preparazione", needsOf(s, base, "Disegno", "Preparazione")[0], "off");
  assert.equal(
    s.def.gates?.some((g) => g.key === "nuovo"),
    false,
  );
});

test("una fase che cambia nome non fa sembrare nuovo ciò che serviva già", () => {
  const s = state();
  const base = state();
  rename(s, base, "project", "Lavori", "In corso");
  setMode(s, base, "Preparazione", "In corso", needsOf(s, base, "Preparazione", "In corso")[0], "off");
  assert.deepEqual(brief(s, base, "Preparazione", "In corso"), ["reviews:off", "budget:warn", "codice:stop"]);
});

test("un ritorno è una freccia come le altre, e una fase fuori dal percorso ha il suo passaggio", () => {
  const d = def();
  assert.equal(stepIndex(d, "Lavori", "Preparazione"), 3);
  assert.equal(stepIndex(d, "", "Sospeso"), 4);
  assert.equal(stepIndex(d, "Disegno", "Lavori"), -1);
  // Un passaggio che fa solo il programma, e uno che parte da qualunque fase.
  d.transitions.push(
    { from: ["Disegno"], to: "Lavori", system: true },
    { from: ["*"], to: "Chiuso", label: "Annulla" },
  );
  assert.equal(stepIndex(d, "Disegno", "Lavori"), 5);
  assert.equal(stepIndex(d, "Preparazione", "Chiuso"), 6);
});

test("nella prima fase parte ciò che parte alla nascita, e le valutazioni si contano a parte", () => {
  const d = def();
  assert.deepEqual(
    startsIn(d, "Disegno").map((r) => r.key),
    ["a"],
  );
  assert.deepEqual(startCounts(startsIn(d, "Preparazione")), { reviews: 1, others: 1 });
  assert.deepEqual(startCounts(startsIn(d, "Lavori")), { reviews: 0, others: 0 });
});

test("si riconosce chi aspetta le valutazioni e chi il budget", () => {
  const [reviews, budget] = def().gates!;
  assert.deepEqual([asksReviews(reviews), asksBudget(reviews)], [true, false]);
  assert.deepEqual([asksReviews(budget), asksBudget(budget)], [false, true]);
});
