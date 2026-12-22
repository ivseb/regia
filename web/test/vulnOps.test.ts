// Operazioni fuori produzione (src/pages/vulnerabilities/vulnOps.ts): gruppi degli stati, pulsante acceso, spento o
// nascosto, stato del tipo nel catalogo, SHA da approvare, limiti, dettagli tecnici. `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import {
  toApprove2,
  dettagli,
  doveSbloccare,
  statusGroup,
  invalidLimits,
  pulsante,
  shaBreve,
  typeStatus,
} from "../src/pages/vulnerabilities/vulnOps.ts";

test("gruppi degli stati: in corso, riuscite, fallite, fermate", () => {
  assert.equal(statusGroup("checking"), "active");
  assert.equal(statusGroup("running"), "active");
  assert.equal(statusGroup("succeeded"), "succeeded");
  assert.equal(statusGroup("failed"), "failed");
  assert.equal(statusGroup("blocked"), "stopped");
  assert.equal(statusGroup("rejected"), "stopped");
});

test("pulsante: acceso se pronta, spento con il motivo (anche senza azione, se lo chiede il chiamante), nascosto a vulnerabilità chiusa", () => {
  assert.deepEqual(pulsante("ready"), { show: true, enabled: true });
  for (const s of ["read_only", "unapproved", "blocked", "forbidden"]) {
    assert.deepEqual(pulsante(s), { show: true, enabled: false, reason: s });
  }
  // Senza azione nel catalogo: nascosto di norma («Rilancia l'analisi» nelle tabelle), spento col motivo per la correzione.
  assert.deepEqual(pulsante("none"), { show: false });
  assert.deepEqual(pulsante("none", { withoutActionOff: true }), { show: true, enabled: false, reason: "none" });
  // A vulnerabilità chiusa non c'è nulla da preparare: nascosto comunque.
  assert.deepEqual(pulsante("closed"), { show: false });
  assert.deepEqual(pulsante("closed", { withoutActionOff: true }), { show: false });
  assert.deepEqual(pulsante(undefined, { withoutActionOff: true }), { show: false });
  assert.deepEqual(pulsante(undefined), { show: false });
  assert.deepEqual(pulsante("sconosciuto"), { show: false });
});

test("dove si sblocca un pulsante spento", () => {
  assert.equal(doveSbloccare("none"), "prepare");
  assert.equal(doveSbloccare("read_only"), "prepare");
  assert.equal(doveSbloccare("unapproved"), "actions");
  assert.equal(doveSbloccare("blocked"), "actions");
  assert.equal(doveSbloccare("forbidden"), null);
  assert.equal(doveSbloccare("ready"), null);
});

test("stato del tipo nel catalogo: la migliore fra le azioni attive di quel tipo", () => {
  const a = (kind: string, state: string, enabled = true) => ({ kind, state, enabled });
  assert.equal(typeStatus([], "rescan"), "none");
  assert.equal(typeStatus(null, "rescan"), "none");
  assert.equal(typeStatus([a("prepare_fix", "ready")], "rescan"), "none");
  assert.equal(typeStatus([a("rescan", "ready", false)], "rescan"), "none");
  assert.equal(typeStatus([a("rescan", "read_only")], "rescan"), "read_only");
  assert.equal(typeStatus([a("rescan", "read_only"), a("rescan", "unapproved")], "rescan"), "unapproved");
  assert.equal(typeStatus([a("rescan", "unapproved"), a("rescan", "ready")], "rescan"), "ready");
  // Il file cambiato solo su alcuni servizi non spegne il pulsante: decide il server alla richiesta.
  assert.equal(typeStatus([a("rescan", "blocked")], "rescan"), "ready");
});

test("SHA da approvare: unici, con i servizi, senza gli approvati e senza gli errori", () => {
  const f = (service: string, sha: string, error = "") => ({ service, sha, error });
  const files = [
    f("ordini", "aaa"),
    f("pagamenti", "bbb"),
    f("catalogo", "aaa"),
    f("rotto", "", "404"),
    f("vecchio", "ccc"),
  ];
  assert.deepEqual(toApprove2(files, [{ sha: "ccc" }]), [
    { sha: "aaa", services: ["ordini", "catalogo"] },
    { sha: "bbb", services: ["pagamenti"] },
  ]);
  assert.deepEqual(toApprove2(null, null), []);
  assert.deepEqual(toApprove2(files, [{ sha: "aaa" }, { sha: "bbb" }, { sha: "ccc" }]), []);
});

test("SHA breve: i primi 12 caratteri", () => {
  assert.equal(shaBreve("0123456789abcdef0123"), "0123456789ab");
  assert.equal(shaBreve(""), "");
  assert.equal(shaBreve(null), "");
});

test("limiti: gli stessi intervalli del server", () => {
  assert.deepEqual(invalidLimits({ per_service_hour: 6, per_tenant_hour: 60, window_minutes: 30 }), []);
  assert.deepEqual(invalidLimits({ per_service_hour: 1, per_tenant_hour: 10000, window_minutes: 0 }), []);
  assert.deepEqual(invalidLimits({ per_service_hour: 0, per_tenant_hour: 10001, window_minutes: 1441 }), [
    "per_service_hour",
    "per_tenant_hour",
    "window_minutes",
  ]);
  assert.deepEqual(invalidLimits({ per_service_hour: 2.5, per_tenant_hour: 60, window_minutes: -1 }), [
    "per_service_hour",
    "window_minutes",
  ]);
});

test("dettagli tecnici: solo le voci con un valore, nell'ordine dato", () => {
  const op = { engine: "github", sha: "abc", run_id: "", run_url: null, expected_ref: "regia/op-3", detail: undefined };
  assert.deepEqual(dettagli(op, ["engine", "sha", "run_id", "expected_ref", "detail"]), [
    ["engine", "github"],
    ["sha", "abc"],
    ["expected_ref", "regia/op-3"],
  ]);
});
