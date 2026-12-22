// Righe del registro scritte con i codici italiani di prima: si mostrano con l'etichetta del codice
// nuovo (`pnpm test`).
import { test } from "node:test";
import assert from "node:assert/strict";
import { registerHooks } from "node:module";
import { setLang } from "../src/i18n/core.ts";

registerHooks({
  resolve(specifier, context, next) {
    if (specifier.startsWith(".") && !/\.[a-z]+$/.test(specifier) && context.parentURL?.includes("/src/")) {
      return next(`${specifier}.ts`, context);
    }
    return next(specifier, context);
  },
});

await setLang("it", false);
const { actionLabel, adminReviewLabel, currentAction } = await import("../src/pages/audit/auditLabels.ts");

test("i codici vecchi del registro diventano quelli nuovi", () => {
  assert.equal(currentAction("process.vigore"), "process.validity");
  assert.equal(currentAction("avvio.step.guida"), "setup.step.guide");
  assert.equal(currentAction("avvio.model.apply"), "setup.model.apply");
  assert.equal(currentAction("coinvolgi.apply"), "involve.apply");
  assert.equal(currentAction("azione_pronta.norma"), "ready_action.regulation");
  assert.equal(currentAction("azione_pronta.sla"), "ready_action.sla");
  assert.equal(currentAction("pianodoc.recalc"), "docplan.recalc");
  assert.equal(currentAction("process.publish"), "process.publish");
});

test("una riga vecchia ha la stessa etichetta di una nuova", () => {
  assert.equal(actionLabel("avvio.step.collaudo"), actionLabel("setup.step.trial"));
  assert.notEqual(actionLabel("pianodoc.recalc"), "pianodoc.recalc");
});

test("gli interventi d'ufficio da riesaminare si leggono con una frase, senza codici né identificativi", () => {
  assert.equal(adminReviewLabel("confidential.read"), "ha aperto la richiesta riservata");
  assert.equal(adminReviewLabel("responsibilities.rules"), "Regole delle responsabilità aggiornate");
  assert.equal(adminReviewLabel("approval.decision · Budget 2027"), "Decisione di approvazione · Budget 2027");
  assert.equal(
    adminReviewLabel("config.change.skipped · approval_policy · 9fa25afa-674f-7be2-b962-eb92137859fc"),
    "Modifica sensibile pubblicata senza seconda approvazione · Chi approva (un iter)",
  );
  assert.equal(adminReviewLabel("role.separation"), "ha assegnato ruoli incompatibili");
});
