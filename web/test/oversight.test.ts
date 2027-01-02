// Le frasi del governo dei progetti: dicono chi deve muoversi e da quanto, e il nome di una persona solo se c'è.
import { test } from "node:test";
import assert from "node:assert/strict";
import { setLang, tr } from "../src/i18n/core.ts";
import type { OverseenProject, Overview, Skip, Step, Wait } from "../src/api/oversightApi.ts";
import {
  countsText,
  narrow,
  options,
  reasonText,
  skipDetail,
  skipText,
  stepNote,
  summaryText,
  team,
  termText,
} from "../src/pages/oversight/words.ts";

await setLang("it");
const t = tr as Parameters<typeof reasonText>[0];

const project = (id: string, p: Partial<OverseenProject> = {}): OverseenProject => ({
  id,
  key: id,
  title: id,
  coordinators: [],
  departments: [],
  phase: "Lavori",
  days: 1,
  max_days: 0,
  state: "ok",
  reasons: [],
  next: null,
  counts: { due: 0, on_time: 0, late: 0, skipped: 0, missed: 0 },
  ...p,
});

test("the reason says who, for how long and what the limit was", () => {
  assert.equal(
    reasonText(t, { code: "wait_review", what: "Sicurezza", who: "Team X", days: 14, limit: 5 }),
    "La valutazione «Sicurezza» aspetta Team X da 14 giorni, il termine era 5.",
  );
  assert.equal(
    reasonText(t, { code: "wait_approval", what: "Budget", days: 1 }),
    "La decisione su «Budget» aspetta da 1 giorno.",
  );
  assert.equal(reasonText(t, { code: "signal_plan_over_budget" }), "Il piano costa più del budget approvato.");
});

test("a person is named only when the server sends the name, which is only when late", () => {
  const late: Step = { kind: "review", what: "x", status: "missed", who: "Team X", people: ["Bea"], days: 6, limit: 5 };
  assert.equal(stepNote(t, late), "Aspetta Team X (Bea) da 6 giorni, il termine era 5");
  const open: Step = { ...late, status: "open", people: undefined, days: 3 };
  assert.equal(stepNote(t, open), "Tocca a Team X; ancora 2 giorni");
  assert.equal(team(t, { people: ["Bea"] }), "Chi deve rispondere");
});

test("time left, due today and days over the limit", () => {
  const w = { days: 5, limit: 5, late: 0 } as Wait;
  assert.equal(termText(t, w), "scade oggi");
  assert.equal(termText(t, { ...w, days: 4 }), "ancora 1 giorno");
  assert.equal(termText(t, { ...w, days: 8, late: 3 }), "3 giorni oltre il termine");
  assert.equal(termText(t, { ...w, limit: 0 }), "");
  assert.equal(
    stepNote(t, { kind: "phase", what: "x", status: "open", limit: 5 }),
    "È qui da meno di un giorno, il massimo è 5",
  );
});

test("the summary counts states and what changed since the last meeting", () => {
  const list = [project("a", { state: "stalled", change: "worse" }), project("b", { state: "watch" }), project("c")];
  assert.equal(summaryText(t, list, null), "3 progetti aperti. 2 hanno bisogno di attenzione: 1 fermo, 1 da seguire.");
  assert.match(summaryText(t, list, "2026-12-18T10:00:00Z"), /Dalla riunione del 18 dicembre: 1 peggiorato\.$/);
  assert.match(summaryText(t, [project("c")], "2026-12-18T10:00:00Z"), /in regola\. Dalla .* non è cambiato niente\.$/);
  assert.equal(summaryText(t, [], null), "Nessun progetto con questi filtri.");
});

test("counts leave out what is zero, except what was on time", () => {
  assert.equal(
    countsText(t, { due: 3, on_time: 0, late: 0, skipped: 1, missed: 2 }),
    "3 passi dovuti finora: 0 nei tempi, 1 saltato con un motivo, 2 in ritardo e ancora da fare.",
  );
});

test("filters narrow every list, not only the projects", () => {
  const ann = { id: "1", name: "Ann" };
  const bob = { id: "2", name: "Bob" };
  const o = {
    projects: [project("a", { coordinators: [bob] }), project("b", { coordinators: [ann, bob], departments: [ann] })],
    waits: [{ project_id: "a" }, { project_id: "b" }],
    skips: [{ project_id: "a" }],
    missing: [{ project_id: "b" }],
  } as unknown as Overview;
  const seen = narrow(o, "1", "");
  assert.deepEqual([seen.projects.length, seen.waits.length, seen.skips.length, seen.missing.length], [1, 1, 0, 1]);
  assert.equal(narrow(o, "2", "1").projects[0].id, "b");
  // Cambiando coordinatore o reparto cambia il perimetro: gli elenchi ripartono dalla prima pagina.
  assert.equal(new Set([narrow(o, "", ""), narrow(o, "1", ""), narrow(o, "", "1")].map((x) => x.scope)).size, 3);
  assert.deepEqual(
    options(o.projects, (p) => p.coordinators),
    [ann, bob],
  );
});

test("an action by an administrator is said with words, also for a single field", () => {
  const s = { kind: "by_admin", what: "field.locked.budget" } as Skip;
  assert.equal(skipText(t, s), "Chi amministra Regia ha modificato un dato bloccato");
  assert.equal(
    skipText(t, { ...s, what: "projects.installments" }),
    "Intervento di chi amministra Regia: Rate del progetto cambiate",
  );
  assert.doesNotMatch(skipText(t, { ...s, what: "x.y" }), /x\.y/);
  assert.equal(skipDetail(t, { ...s, detail: ["Privacy · PRJ"] }, "PRJ"), "Privacy · PRJ");
  assert.equal(skipDetail(t, { ...s, detail: ["PRJ"] }, "PRJ"), "");
});
