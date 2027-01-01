// Il pulsante principale di un elemento è il passaggio in avanti: `pnpm test`.
import { test } from "node:test";
import assert from "node:assert/strict";
import { asksFirst, cancelStep, needsConfirm, primaryFirst, stepWarnings } from "../src/lib/transitions.ts";

const t = (to: string, forward?: boolean) => ({
  to,
  label: to,
  comment_required: false,
  gates: [],
  blocked: [],
  forward,
});

test("in Triage «Rimanda» non passa davanti al passaggio in avanti", () => {
  const ts = [t("Bozza", false), t("Valutazione", true), t("Respinta", false)];
  assert.deepEqual(
    primaryFirst(ts).map((x) => x.to),
    ["Valutazione", "Bozza", "Respinta"],
  );
});

test("senza passaggio in avanti l'ordine resta quello del processo", () => {
  const ts = [t("Bozza", false), t("Respinta", false)];
  assert.deepEqual(primaryFirst(ts), ts);
  assert.deepEqual(primaryFirst([]), []);
});

test("un passaggio importante o con qualcosa da dire non parte dalla ricerca rapida senza conferma", () => {
  const plain = t("Valutazione", true);
  const close = { ...plain, confirm: "close" };
  const warned = { ...plain, gates: [{ key: "budget_freed", name: "Soldi", passed: true, warning: true }] };
  const passed = { ...plain, gates: [{ key: "plan", name: "Piano", passed: true }] };
  assert.deepEqual([plain, close, warned, passed].map(needsConfirm), [false, true, true, false]);
  assert.deepEqual(
    stepWarnings(warned).map((g) => g.key),
    ["budget_freed"],
  );
  assert.equal(asksFirst(plain, "story"), false);
  assert.equal(asksFirst({ ...plain, comment_required: true }, "story"), true);
  assert.equal(asksFirst(close, "project"), true);
  assert.equal(asksFirst(plain, "risk"), true);
});

test("«Annulla» si propone solo se il processo lo permette adesso", () => {
  const cancel = { ...t("Ritirato", false), label: "Ritira", confirm: "cancel" as const };
  assert.equal(cancelStep([t("Consegnato", true)]), undefined);
  assert.equal(cancelStep([t("Consegnato", true), cancel]), cancel);
  assert.equal(cancelStep([{ ...cancel, blocked: ["manca un controllo"] }]), undefined);
  assert.equal(cancelStep([{ ...cancel, comment_required: true }]), undefined);
});
