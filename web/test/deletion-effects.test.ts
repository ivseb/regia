// Che cosa si legge prima di eliminare, chiudere o annullare: solo le conseguenze che ci sono davvero.
import assert from "node:assert/strict";
import test from "node:test";
import { setLang } from "../src/i18n/core.ts";
import { closingEffects } from "../src/pages/audit/closeEngagementModel.ts";
import { integrationLosses } from "../src/pages/devsecops/deleteIntegrationModel.ts";
import { afterRemovingRules } from "../src/pages/devsecops/gateRulesRemoval.ts";
import { treatmentLosses } from "../src/pages/privacy/treatmentDeletionModel.ts";
import { abortLosses } from "../src/pages/test/abortRunModel.ts";

await setLang("it", false);

test("eliminare un collegamento dice quanti dati e associazioni si perdono, senza righe a zero", () => {
  assert.deepEqual(integrationLosses({ kind: "repositories", links: { total: 12, confirmed: 1 } }), [
    "12 repository escono da Regia",
    "Si perde 1 associazione con un'applicazione: collegando di nuovo lo strumento va rifatta",
  ]);
  assert.deepEqual(
    integrationLosses({
      kind: "units",
      links: { total: 2, confirmed: 0 },
      read: { test_sets: 3, runs: 40, defects: 0 },
    }),
    [
      "2 unità escono da Regia",
      "Si cancellano 3 test set letti da qui",
      "Si cancellano 40 esecuzioni di test con i loro esiti",
    ],
  );
  assert.deepEqual(integrationLosses({ kind: "services", links: { total: 0, confirmed: 0 } }), []);
});

test("tolte le regole di un ambiente valgono quelle comuni, se ci sono e non sono spente", () => {
  assert.equal(afterRemovingRules("prod", [{ environment: "*", mode: "warn" }]), "common");
  assert.equal(afterRemovingRules("prod", [{ environment: "*", mode: "off" }]), "open");
  assert.equal(afterRemovingRules("prod", [{ environment: "prod", mode: "block" }]), "open");
  assert.equal(afterRemovingRules("*", [{ environment: "*", mode: "block" }]), "othersOpen");
});

test("chiudere un incarico elenca ciò che resta a metà", () => {
  assert.deepEqual(
    closingEffects({ controls: 5, reviewed: 3, open_requests: 1, open_findings: 0 }, [
      { sample_pending: 2 },
      { sample_pending: 1 },
    ]),
    [
      "2 controlli restano da esaminare",
      "3 campioni restano senza esito",
      "1 richiesta resta aperta: si può ancora chiudere",
      "Non si aggiungono più campioni, richieste e rilievi",
    ],
  );
  assert.equal(closingEffects({ controls: 1, reviewed: 1, open_requests: 0, open_findings: 0 }, []).length, 1);
});

test("eliminare un trattamento nomina la DPIA e le violazioni solo se ci sono", () => {
  assert.deepEqual(treatmentLosses({ dpia: { id: "d", status: "approved" }, incidents: 1 }), [
    "Il trattamento esce dal registro",
    "Si cancella anche la sua DPIA, con le valutazioni e i pareri",
    "1 violazione perde il legame con questo trattamento",
  ]);
  assert.equal(treatmentLosses({ dpia: null, incidents: 0 }).length, 1);
});

test("annullare un'esecuzione conta i passi registrati e vede i bug nati dai passi", () => {
  const bug = { id: "b", key: "WEB-1", title: "Bug" } as never;
  assert.deepEqual(
    abortLosses([
      { status: "passed", bug: null },
      { status: "no_run", bug: null },
    ]),
    { recorded: 1, total: 2, hasBug: false },
  );
  assert.equal(abortLosses([{ status: "failed", bug }]).hasBug, true);
});
