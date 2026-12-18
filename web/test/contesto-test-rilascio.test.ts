import { test } from "node:test";
import assert from "node:assert/strict";
import { executedPct, passiDaRileggere } from "../src/pages/test/contesto.ts";
import { confrontoCertificato, percorsoCertificato } from "../src/pages/confrontoCertificato.ts";

test("Il promemoria distingue riferimenti espliciti all’ambiente da parole generiche", () => {
  const steps = [
    { position: 1, action: "Usa il portale in collaudo", expected: "" },
    { position: 2, action: "Verifica esito test", expected: "" },
    { position: 3, action: "Login", expected: "Entrato in produzione" },
  ];
  assert.deepEqual(passiDaRileggere("production", steps), [1]);
  assert.deepEqual(passiDaRileggere("UAT", steps), [3]);
  assert.deepEqual(passiDaRileggere("custom", steps), []);
});
test("Il link alla versione non torna all’anteprima", () => {
  assert.equal(percorsoCertificato("/c", 2), "/c?versione=2");
  assert.equal(percorsoCertificato("/c"), "/c");
});
test("Due rilasci diversi a parità di numero e test non misurati restano distinguibili", () => {
  const sample = (id: string, counted: boolean) => ({
    releases: [{ id }],
    approvals: [],
    test_totals: { counted, executed: 0, failed: 0 },
  });
  const result = confrontoCertificato(sample("a", false), sample("b", true));
  assert.deepEqual(result.added, [{ id: "b" }]);
  assert.deepEqual(result.removed, [{ id: "a" }]);
  assert.deepEqual(
    result.changes.map((x) => [x.before, x.after]),
    [
      [null, 0],
      [null, 0],
    ],
  );
});

test("Conclusi, bloccati, incompleti e nessun caso applicabile", () => {
  const c = { planned: 4, passed: 3, failed: 0, blocked: 0, not_completed: 0, no_run: 0, na: 0 };
  assert.equal(executedPct({ ...c, blocked: 1 }), 75);
  assert.equal(executedPct({ ...c, not_completed: 1 }), 75);
  assert.equal(executedPct({ ...c, failed: 1 }), 100);
  assert.equal(executedPct({ ...c, na: 1 }), 100);
  assert.equal(executedPct({ ...c, passed: 0, na: 4 }), null);
});
