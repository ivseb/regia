// Le valutazioni del percorso: i casi si leggono dalle regole e, cambiandoli, le regole restano in ordine.
import { test } from "node:test";
import assert from "node:assert/strict";
import type { Definition, Rule } from "../src/api";
import { changesOf, pathChanged, published, type PanelState } from "../src/pages/elementPanel/model.ts";
import {
  casesOf,
  gatedPhases,
  openedTypes,
  openingsOf,
  restoreReview,
  setOpening,
  whenOf,
  waitAt,
  type ReviewState,
} from "../src/pages/elementPanel/reviews.ts";

const open = (key: string, on: string, ref: string, when?: string, each?: string): Rule => ({
  key,
  name: key,
  on,
  ...(when ? { when } : {}),
  actions: [{ kind: "open_review", ref, ...(each ? { when: each } : {}) }],
});
const def = (): Definition => ({
  phases: [
    { name: "Disegno", category: "todo" },
    { name: "Preparazione", category: "in_progress" },
    { name: "Lavori", category: "in_progress" },
  ],
  initial: "Disegno",
  transitions: [
    { from: ["Disegno"], to: "Preparazione", label: "Prepara" },
    { from: ["Preparazione"], to: "Lavori", label: "Avvia", gates: ["closed"] },
  ],
  gates: [{ key: "closed", name: "Valutazioni chiuse", condition: "-open_mandatory_project_assessments: >0" }],
  rules: [
    open("size", "create", "size"),
    open("sec", "review:size", "security", "security_class: Critica oppure project_size: Grande, Media"),
    open("sec_fix", "change:methodology", "security", "methodology: Correttiva"),
    open("priv", "change:personal_data", "privacy", "personal_data: sì"),
    open("priv_born", "create", "privacy", "personal_data: sì"),
    open("wp", "enter:Preparazione", "wp_security", undefined, "criticality: high"),
  ],
});
const fields = [{ key: "personal_data" }, { key: "methodology" }, { key: "uses_ai" }];
const w = { fields, name: (r: Rule) => `auto ${r.on} ${r.when ?? ""}`.trim() };
const type = (key: string): ReviewState => ({
  key,
  name: key,
  scope: key.startsWith("wp") ? "work_package" : "project",
  unit: "Team",
  canEdit: true,
  unit_id: "u",
  owner_roles: ["pm"],
  compile_days: 0,
  sla_days: 5,
  escalation_days: 0,
  watch_days: 0,
  watch_roles: [],
  mandatory: true,
});
const state = (): PanelState =>
  published(def(), [], [], [], ["size", "security", "privacy", "wp_security", "ai"].map(type));
const moments = (d: Definition, t: string, each = false) => openingsOf(d, t, each).map((o) => [o.moment, o.when]);

test("i casi di una valutazione si leggono dalle regole; nascita e cambio dello stesso dato sono uno solo", () => {
  const d = def();
  assert.deepEqual(openedTypes(d), ["size", "security", "privacy", "wp_security"]);
  assert.deepEqual(moments(d, "size"), [["create", ""]]);
  assert.deepEqual(moments(d, "security"), [
    ["review:size", "security_class: Critica oppure project_size: Grande, Media"],
    ["change:methodology", "methodology: Correttiva"],
  ]);
  assert.deepEqual(moments(d, "privacy"), [["declared", "personal_data: sì"]]);
  assert.equal(openingsOf(d, "privacy", false)[0].sources.length, 2);
  assert.deepEqual(moments(d, "wp_security", true), [["enter:Preparazione", "criticality: high"]]);
});

test("un caso cambia senza toccare gli altri, e il nome della regola segue", () => {
  const d = def();
  setOpening(d, "security", false, openingsOf(d, "security", false)[0], { moment: "create", when: "" }, w);
  assert.deepEqual(moments(d, "security"), [
    ["create", ""],
    ["change:methodology", "methodology: Correttiva"],
  ]);
  assert.equal(d.rules!.find((r) => r.key === "sec")?.name, "auto create");
  assert.equal(d.rules!.find((r) => r.key === "sec_fix")?.name, "sec_fix");
  assert.equal(d.rules!.length, 6);
});

test("«appena lo si dichiara» scrive una regola alla nascita e una per ogni dato che può cambiare", () => {
  const d = def();
  const two = "personal_data: sì oppure uses_ai: sì";
  setOpening(d, "privacy", false, openingsOf(d, "privacy", false)[0], { moment: "declared", when: two }, w);
  const mine = d.rules!.filter((r) => r.actions[0].ref === "privacy");
  assert.deepEqual(mine.map((r) => r.on).sort(), ["change:personal_data", "change:uses_ai", "create"]);
  assert.ok(mine.every((r) => r.when === two));
  assert.deepEqual(moments(d, "privacy"), [["declared", two]]);
  // Tornando a tutti, alla nascita, ne resta una.
  setOpening(d, "privacy", false, openingsOf(d, "privacy", false)[0], { moment: "create", when: "" }, w);
  assert.deepEqual(moments(d, "privacy"), [["create", ""]]);
  assert.equal(d.rules!.filter((r) => r.actions[0].ref === "privacy").length, 1);
});

test("sulle applicazioni la condizione sta nell'azione, e una regola che fa anche altro resta", () => {
  const d = def();
  const wp = d.rules!.find((r) => r.key === "wp")!;
  wp.actions.push({ kind: "notify" });
  setOpening(d, "wp_security", true, openingsOf(d, "wp_security", true)[0], { moment: "enter:Lavori", when: "" }, w);
  assert.deepEqual(wp.actions, [{ kind: "notify" }]);
  const made = d.rules!.find((r) => r.actions[0].ref === "wp_security")!;
  assert.equal(made.on, "enter:Lavori");
  assert.equal(made.when, undefined);
  assert.equal(made.actions[0].when, undefined);
});

test("una valutazione che non serve più si toglie e si rimette com'era", () => {
  const s = state();
  const base = state();
  for (const o of openingsOf(s.def, "security", false)) setOpening(s.def, "security", false, o, null, w);
  s.reviews.find((x) => x.key === "security")!.sla_days = 9;
  assert.deepEqual(moments(s.def, "security"), []);
  assert.deepEqual(changesOf(base, s).reviews, [{ key: "security", sla_days: 9 }]);
  restoreReview(s, base, "security");
  assert.equal(pathChanged(base, s), false);
  assert.deepEqual(changesOf(base, s), {});
});

test("una valutazione aggiunta ha la sua regola, e i tempi viaggiano da soli", () => {
  const s = state();
  const base = state();
  setOpening(s.def, "ai", false, undefined, { moment: "create", when: "" }, w);
  assert.deepEqual(moments(s.def, "ai"), [["create", ""]]);
  const ai = s.reviews.find((x) => x.key === "ai")!;
  [ai.compile_days, ai.watch_roles, ai.watch_days] = [7, ["pmo"], 3];
  assert.deepEqual(changesOf(base, s).reviews, [{ key: "ai", compile_days: 7, watch_days: 3, watch_roles: ["pmo"] }]);
});

test("si sa in quale fase non si entra con una valutazione aperta", () => {
  const d = def();
  assert.deepEqual(gatedPhases(d, false), ["Lavori"]);
  assert.deepEqual(gatedPhases(d, true), []);
  d.gates![0].condition = "-open_mandatory_assessments: >0";
  assert.deepEqual(gatedPhases(d, true), ["Lavori"]);
});

test("i casi semplici si scelgono a righe, quelli composti no", () => {
  const src = "security_class: Critica oppure project_size: Grande, Media";
  assert.equal(whenOf(casesOf(src)!), src);
  assert.deepEqual(casesOf(""), []);
  assert.equal(casesOf("security_class: Critica project_size: Grande"), null);
  assert.equal(casesOf("budget: >100"), null);
});

test("se nessuna fase aspetta le valutazioni, sceglierla scrive il controllo una volta sola", () => {
  const d = def();
  d.gates = [];
  d.transitions[1].gates = undefined;
  assert.deepEqual(gatedPhases(d, true), []);
  waitAt(d, "Lavori", "Chiuse", "Ce n'è una aperta");
  waitAt(d, "Lavori", "Chiuse", "Ce n'è una aperta");
  assert.deepEqual(gatedPhases(d, true), ["Lavori"]);
  assert.deepEqual(gatedPhases(d, false), ["Lavori"]);
  assert.equal(d.gates.length, 1);
});
