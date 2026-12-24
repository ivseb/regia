// Il pannello di un elemento: percorso, dati e legami restano coerenti a ogni modifica.
import { test } from "node:test";
import assert from "node:assert/strict";
import type { Definition } from "../src/api";
import type { LinkState } from "../src/api/elementPanelApi";
import {
  changesOf,
  drop,
  entries,
  insertAfter,
  isEmpty,
  lockedFrom,
  mainPath,
  pathChanged,
  phaseCounts,
  published,
  rename,
  requiredFrom,
  returns,
  setRequiredFrom,
  shift,
  untilFor,
  withDraft,
} from "../src/pages/elementPanel/model.ts";
import { renameInCondition } from "../src/pages/processEditor/model.ts";

const def = (): Definition => ({
  phases: [
    { name: "Bozza", category: "todo" },
    { name: "Triage", category: "in_progress" },
    { name: "Decisione", category: "in_progress" },
    { name: "Chiusa", category: "done" },
    { name: "Sospesa", category: "in_progress", off_path: true },
  ],
  initial: "Bozza",
  transitions: [
    { from: ["Bozza"], to: "Triage", label: "Invia" },
    { from: ["Triage"], to: "Decisione", label: "Chiedi", roles: ["pm"], gates: ["sponsor"] },
    { from: ["Decisione"], to: "Chiusa", label: "Chiudi", roles: ["owner"] },
    { from: ["Decisione"], to: "Bozza", label: "Riporta in bozza" },
    { from: ["Sospesa"], to: "Triage", label: "Riprendi" },
    { from: ["Triage"], to: "Sospesa", label: "Sospendi" },
  ],
  gates: [{ key: "sponsor", name: "Sponsor", condition: "role.sponsor: presente", message: "manca" }],
  rules: [{ key: "r", name: "r", on: "enter:Decisione", when: "state: Decisione", actions: [{ kind: "notify" }] }],
});
const link: LinkState = {
  key: "nasce",
  enabled: true,
  from_phase: "",
  to_phase: "",
  kind: "create",
  from: "req",
  to: "prj",
  fixed: false,
  from_default: "Decisione",
  to_default: "Pianificazione",
};
const base = () =>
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
        required_from: "Decisione",
        editable_until: "Triage",
        settings: {},
        visible: true,
        required_now: false,
      },
    ],
    [{ key: "importo", name: "Importo", kind: "data", until: "Triage" }],
    [link],
  );

test("senza modifiche non parte nulla", () => {
  const b = base();
  assert.ok(isEmpty(changesOf(b, structuredClone(b))));
  assert.equal(pathChanged(b, structuredClone(b)), false);
});

test("rinominare una fase porta con sé dati, legami, regole e condizioni", () => {
  const b = base();
  const s = structuredClone(b);
  assert.equal(rename(s, b, "req", "Decisione", "triage"), false, "un nome già usato non si accetta");
  assert.ok(rename(s, b, "req", "Decisione", "Comitato"));
  assert.ok(rename(s, b, "req", "Comitato", "Comitato IT"));
  assert.deepEqual(changesOf(b, s), { phase_map: { Decisione: "Comitato IT" } });
  assert.equal(s.fields[0].from, "Comitato IT");
  assert.equal(s.links[0].from_default, "Comitato IT");
  assert.equal(s.def.rules![0].on, "enter:Comitato IT");
  assert.equal(s.def.rules![0].when, 'state: "Comitato IT"');
  assert.ok(rename(s, b, "req", "Comitato IT", "Decisione"));
  assert.ok(isEmpty(changesOf(b, s)), "tornare al nome di prima annulla la modifica");
});

test("togliere una fase ricuce il percorso e sposta ciò che la citava", () => {
  const b = base();
  const s = structuredClone(b);
  drop(s, b, "req", "Triage", "Decisione");
  assert.deepEqual(
    mainPath(s.def).map((p) => p.name),
    ["Bozza", "Decisione", "Chiusa"],
  );
  assert.deepEqual(changesOf(b, s).phase_map, { Triage: "Decisione" });
  assert.equal(s.fields[0].until, "Decisione");
  assert.equal(s.locks.importo, "Decisione");
  const forward = s.def.transitions[entries(s.def, "Decisione")[0]];
  assert.deepEqual([forward.from, forward.label], [["Bozza"], "Chiedi"]);
  assert.ok(s.def.transitions.some((t) => t.to === "Decisione" && t.from.includes("Sospesa")));
  assert.ok(s.def.transitions.some((t) => t.to === "Sospesa" && t.from.includes("Decisione")));
  assert.ok(s.def.transitions.every((t) => !t.from.includes("Triage") && t.to !== "Triage"));
});

test("aggiungere e spostare una fase tiene i passaggi in avanti", () => {
  const s = structuredClone(base());
  assert.equal(insertAfter(s, "Triage", "Verifica"), "Verifica");
  assert.ok(mainPath(s.def).every((p, i) => i === 0 || entries(s.def, p.name).length > 0));
  shift(s.def, "Verifica", -1);
  const names = mainPath(s.def).map((p) => p.name);
  assert.deepEqual(names, ["Bozza", "Verifica", "Triage", "Decisione", "Chiusa"]);
  names.slice(1).forEach((n, i) => {
    assert.ok(s.def.transitions[entries(s.def, n)[0]].from.includes(names[i]), `si arriva in ${n} da ${names[i]}`);
  });
});

test("un dato di base obbligatorio è un controllo del passaggio", () => {
  const d = def();
  assert.equal(requiredFrom(d, "role.sponsor"), "Decisione");
  setRequiredFrom(d, "role.sponsor", { name: "Sponsor", message: "manca" }, "Triage");
  assert.equal(requiredFrom(d, "role.sponsor"), "Triage");
  assert.equal(d.gates!.length, 1);
  setRequiredFrom(d, "role.sponsor", { name: "Sponsor", message: "manca" }, "");
  assert.equal(requiredFrom(d, "role.sponsor"), "");
  assert.equal(d.gates!.length, 0);
  d.gates = [{ key: "g", name: "g", condition: "importo: presente driver: legge" }];
  d.transitions[1].gates = ["g"];
  setRequiredFrom(d, "importo", { name: "Importo", message: "" }, "");
  assert.equal(d.gates[0].condition, "driver: legge", "il resto del controllo resta");
});

test("bloccato da una fase vuol dire modificabile fino a quella prima", () => {
  assert.equal(lockedFrom(def(), "Triage"), "Decisione");
  assert.equal(untilFor(def(), "Decisione"), "Triage");
  assert.equal(lockedFrom(def(), ""), "");
});

test("la bozza salvata si riapre com'era", () => {
  const b = base();
  const s = structuredClone(b);
  rename(s, b, "req", "Decisione", "Comitato");
  s.fields.unshift({
    key: "nota",
    name: "Nota",
    type: "enum",
    values: ["a", "b"],
    from: "Bozza",
    until: "",
    isNew: true,
    rules: { visible_when: "", section: "" },
  });
  s.fields = s.fields.filter((f) => f.key !== "codice");
  s.locks.importo = "";
  s.links[0].enabled = false;
  const changes = changesOf(b, s);
  assert.equal(changes.fields![0].rules!.required, true, "obbligatorio dalla prima fase vuol dire sempre");
  assert.deepEqual(changes.fields![1], { key: "codice", remove: true });
  assert.deepEqual(changesOf(b, withDraft(b, s.def, changes)), changes);
});

test("ritorni e nomi delle fasi nelle condizioni", () => {
  assert.deepEqual(returns(def()), [{ from: 2, to: 0, label: "Riporta in bozza" }]);
  assert.equal(
    renameInCondition('state: Approvazione, "In corso" driver: Approvazione', "approvazione", "Sì al budget"),
    'state: "Sì al budget", "In corso" driver: Approvazione',
  );
});

test("chi corregge un dato bloccato: conta solo se cambia, in qualunque ordine", () => {
  const b = base();
  b.corrections.importo = ["pmo", "demand_manager"];
  const s = structuredClone(b);
  s.corrections.importo = ["demand_manager", "pmo"];
  assert.ok(isEmpty(changesOf(b, s)), "l'ordine dei ruoli non è una modifica");
  s.corrections.importo = [];
  s.corrections.codice = ["pmo"];
  const changes = changesOf(b, s);
  assert.deepEqual(changes, { corrections: { importo: [], codice: ["pmo"] } });
  assert.deepEqual(changesOf(b, withDraft(b, s.def, changes)), changes, "la bozza si riapre com'era");
  s.fields = [];
  assert.deepEqual(changesOf(b, s).corrections, { importo: [] }, "un dato tolto non ha più una scelta");
});

test("un dato obbligatorio si conta una volta sola, anche se lo impone un controllo", () => {
  const s = base();
  s.fields = [];
  const sponsor = [{ key: "role.sponsor", requirable: true }];
  assert.deepEqual(phaseCounts(s, sponsor, "Decisione"), { data: 1, checks: 0, rules: 1 });
  // Un controllo che chiede altro resta un controllo; uno su un dato che non si può rendere obbligatorio anche.
  s.def.gates![0].condition = "amount > 10";
  assert.deepEqual(phaseCounts(s, sponsor, "Decisione"), { data: 0, checks: 1, rules: 1 });
  s.def.gates![0].condition = "role.sponsor: presente";
  assert.deepEqual(phaseCounts(s, [], "Decisione"), { data: 0, checks: 1, rules: 1 });
});
