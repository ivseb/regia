// Confronto tra due dati e regole sugli elementi collegati: la sintassi, le righe del costruttore e le frasi.
// `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import { setLang, tr } from "../src/i18n/core.ts";

await setLang("it", false);
import { fromGroups, phrase, toGroups } from "../src/configHub/groups.ts";
import { conditionError, refOf } from "../src/pages/processEditor/model.ts";
import {
  actionFits,
  actionPhrase,
  eventPhrase,
  formatEvent,
  parseEvent,
} from "../src/pages/processEditor/rulePhrases.ts";

const refs = { reviewTypes: [], catalogs: [], loaded: true };

test("un altro dato tra graffe: valido, e torna uguale dopo testo → gruppi → testo", () => {
  for (const src of [
    "stima_max: <={budget_approvato}",
    "costo: >{budget_approvato}",
    "fine: >={inizio}",
    "a: {b}",
    "-a: {b}",
  ]) {
    assert.equal(conditionError(src), null, src);
    const g = toGroups(src);
    assert.ok(g, src);
    assert.equal(fromGroups(g), src);
  }
  // L'operatore staccato dal valore si accetta come per le costanti.
  assert.equal(conditionError("estimate_max: <= {approved_budget}"), null);
  assert.equal(fromGroups(toGroups("stima_max: <= {budget_approvato}")!), "stima_max: <={budget_approvato}");
  for (const bad of ["a: <={", "a: <={}", "a: {x", "a: x}"]) assert.notEqual(conditionError(bad), null, bad);
});

test("refOf riconosce solo un dato tra graffe", () => {
  assert.equal(refOf("{Budget_Approvato}"), "budget_approvato");
  assert.equal(refOf("50000"), null);
  assert.equal(refOf("{}"), null);
});

test("il confronto tra due dati si legge a parole, con i nomi dei dati", () => {
  const names = { stima_max: "Stima massima (euro)", budget_approvato: "Budget approvato (euro)" };
  assert.equal(phrase("stima_max: <={budget_approvato}", names), "Stima massima (euro) al massimo Budget approvato");
});

test("evento «un elemento collegato entra in…»: si legge, si scrive e torna uguale", () => {
  for (const on of [
    "linked:enter:significato:esecuzione",
    "linked:enter:categoria:done",
    "linked:enter:In esecuzione",
  ]) {
    assert.equal(formatEvent(parseEvent(on)), on);
  }
  assert.deepEqual(parseEvent("linked:enter:significato:esecuzione"), {
    kind: "linked",
    mode: "meaning",
    value: "esecuzione",
  });
  assert.deepEqual(parseEvent("linked:enter:In esecuzione"), { kind: "linked", mode: "phase", value: "In esecuzione" });
  assert.equal(parseEvent("linked:exit:x").kind, "unknown");
  assert.equal(parseEvent("linked:enter:").kind, "unknown");
  assert.equal(
    eventPhrase(tr, "linked:enter:significato:esecuzione"),
    "un elemento collegato entra in una fase con il significato «In esecuzione»",
  );
  assert.equal(eventPhrase(tr, "linked:enter:categoria:done"), "un elemento collegato entra in una fase «conclusa»");
  assert.equal(eventPhrase(tr, "linked:enter:Approvata"), "un elemento collegato entra nella fase «Approvata»");
});

test("azioni sul collegato: frasi e tipi di elemento per cui valgono", () => {
  assert.equal(actionPhrase(tr, { kind: "create_project" }, refs), "crea il progetto dalla richiesta");
  assert.equal(actionPhrase(tr, { kind: "register_in_portfolio" }, refs), "registra il progetto nel portafoglio");
  assert.equal(
    actionPhrase(tr, { kind: "set_linked_phase", params: { phase: "significato:chiusura" } }, refs),
    "porta gli elementi collegati in una fase con il significato «In chiusura»",
  );
  assert.equal(
    actionPhrase(tr, { kind: "set_linked_phase", params: { phase: "Chiusa" } }, refs),
    "porta gli elementi collegati nella fase «Chiusa»",
  );
  assert.ok(actionFits("create_project", "business_request") && !actionFits("create_project", "project"));
  assert.ok(actionFits("register_in_portfolio", "project") && !actionFits("register_in_portfolio", "business_request"));
  assert.ok(actionFits("set_linked_phase", "project") && !actionFits("set_linked_phase", "risk"));
  assert.ok(actionFits("notify", "risk"));
});
