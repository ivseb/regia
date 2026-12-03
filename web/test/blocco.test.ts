// Il motivo di un passaggio bloccato scritto una volta sola (web/src/pages/blocco.ts). `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import { namesPhase, sentence, withoutBlocked } from "../src/pages/blocco.ts";

test("un motivo che nomina la fase d'arrivo non vuole il nome del pulsante davanti", () => {
  assert.equal(namesPhase("per passare a «Triage» compila: Classificazione", "Triage"), true);
  assert.equal(namesPhase("per passare a «In esecuzione» compila: Piano", "in esecuzione"), true);
  assert.equal(namesPhase("manca il budget approvato", "Pianificazione"), false);
  assert.equal(namesPhase("per passare a «Triage» compila: X", ""), false);
});

test("la frase comincia con la maiuscola", () => {
  assert.equal(sentence("per passare a «Triage» compila: Classificazione"), "Per passare a «Triage» compila: Classificazione");
  assert.equal(sentence(""), "");
});

test("i blocchi della testata non si ripetono nell'elenco di cosa serve", () => {
  const { rest, blocked } = withoutBlocked([{ kind: "blocked" }, { kind: "estimate" }]);
  assert.deepEqual(rest, [{ kind: "estimate" }]);
  assert.equal(blocked, true);
  assert.equal(withoutBlocked([{ kind: "score" }]).blocked, false);
});
