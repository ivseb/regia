// «Quattro occhi»: le frasi di «Cosa cambia» e il riconoscimento di una proposta (`pnpm test`).
import { test } from "node:test";
import assert from "node:assert/strict";
import { setLang } from "../src/i18n/core.ts";

await setLang("it", false);
import { isProposed, kindName, proposalChanges } from "../src/quattroOcchiModel.ts";

test("una risposta 202 con proposed è una proposta", () => {
  assert.equal(isProposed({ proposed: true, proposal_id: "x" }), true);
  assert.equal(isProposed({ id: "x", rules: [] }), false);
  assert.equal(isProposed(undefined), false);
});

test("i campi cambiati diventano righe con prima e dopo, quelli uguali spariscono", () => {
  const c = proposalChanges("gate_policy", [
    { code: "field", params: { field: "mode", before: "warn", after: "block" } },
    { code: "field", params: { field: "override_enabled", before: true, after: true } },
    { code: "item_added", params: { field: "rules", name: "Nessuna vulnerabilità critica" } },
    { code: "item_removed", params: { field: "rules", name: "Test superati" } },
  ]);
  assert.deepEqual(c, [
    { label: "Modalità", before: "warn", after: "block" },
    { label: "Regole", before: "non c'era", after: "Nessuna vulnerabilità critica" },
    { label: "Regole", before: "Test superati", after: "tolto" },
  ]);
});

test("le frasi delle politiche riusano quelle di «Chi approva»", () => {
  const c = proposalChanges("approval_policy", [
    {
      code: "policy.outcome_changed",
      params: { outcome: "approve", before: "Pianificazione", after: "Prioritizzazione" },
    },
    { code: "policy.open_requests", params: { count: 2 } },
  ]);
  assert.equal(c.length, 2);
  assert.ok(c[0].label.includes("Prioritizzazione") && c[0].before === "" && c[0].after === "");
});

test("le frasi intere hanno prima e dopo vuoti", () => {
  const [d, p] = proposalChanges("process_publish", [
    { code: "process_publish", params: { version: 3, in_force: 2 } },
    { code: "process_approval", params: { to: "Approvazione", approval: "Cancello" } },
  ]);
  assert.match(d.label, /versione 3/);
  assert.match(p.label, /Approvazione/);
});

test("le decisioni di applicabilità dicono il nome del perimetro, la motivazione e «tutta l'organizzazione»", () => {
  const c = proposalChanges("control_applicability", [
    {
      code: "decision",
      params: {
        scope: "application",
        target: "01a238e8-0000-0000-0000-000000000000",
        ref: "ARC-3",
        name: "Gestione ordini",
        status: "not_applicable",
        justification: "Non tratta pagamenti",
      },
    },
    { code: "decision", params: { scope: "tenant", target: "", status: "applicable" } },
    {
      code: "decision_removed",
      params: { scope: "process", target: "x", ref: "PRC-2", name: "Fatturazione", status: "not_applicable" },
    },
  ]);
  assert.equal(c[0].label, "Non si applica a ARC-3 · Gestione ordini. Motivazione: «Non tratta pagamenti»");
  assert.equal(c[1].label, "Si applica a tutta l'organizzazione.");
  assert.match(c[2].label, /PRC-2 · Fatturazione/);
  for (const x of c) assert.doesNotMatch(x.label, /01a238e8|tenant \./);
});

test("ogni voce sensibile ha un nome", () => {
  for (const k of ["approval_policy", "gate_policy", "process_publish", "risk_matrix"])
    assert.notEqual(kindName(k), `configurazione.quattroOcchi.kind.${k}`);
});
