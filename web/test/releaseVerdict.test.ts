// La prima riga di un rilascio (src/lib/releaseVerdict.ts): si può installare o no, e che cosa disse il gate di ciò che gira.
import { test } from "node:test";
import assert from "node:assert/strict";
import { verdictOf, type VerdictGate } from "../src/lib/releaseVerdict.ts";

type D = Parameters<typeof verdictOf>[0];
type G = VerdictGate["gates"][number];

const release = (x: object = {}, rest: object = {}): D =>
  ({ release: { version: "2.0", environment: "", at: "2026-12-20", ...x }, arrived: [], ...rest }) as unknown as D;
const planned = (next = "pipeline") =>
  release({}, { plan: { status: "planned", environment: "prod" }, next: { kind: next } });
const gate = (x: object = {}): G =>
  ({ environment: "prod", blocked: false, installed: false, result: "pass", reasons: [], ...x }) as unknown as G;
const says = (gates: G[], x: Partial<VerdictGate> = {}): VerdictGate => ({
  pending: 0,
  unavailable: 0,
  noPolicy: 0,
  gates,
  ...x,
});
const no = gate({
  blocked: true,
  result: "fail",
  reasons: [
    { label: "Vulnerabilità", status: "fail" },
    { label: "Vulnerabilità", status: "fail" },
    { label: "Change", status: "fail" },
    { label: "Test", status: "warn" },
  ],
});

test("prima di installare: sì, no con le regole una volta sola, avviso, override, nessuna regola", () => {
  const stopped = verdictOf(planned(), says([no]))!;
  assert.deepEqual([stopped.answer, stopped.rules, stopped.tone], ["no", ["Vulnerabilità", "Change"], "danger"]);
  assert.equal(verdictOf(planned(), says([gate()]))!.answer, "yes");
  assert.equal(verdictOf(planned(), says([gate({ result: "warn", reasons: [{ label: "Test" }] })]))!.answer, "warn");
  assert.equal(verdictOf(planned(), says([gate({ accepted: { how: "override" } })]))!.answer, "override");
  assert.equal(verdictOf(planned(), says([], { noPolicy: 1 }))!.answer, "free");
});

test("non si dice «si può» senza change autorizzato, né senza la risposta del gate", () => {
  assert.equal(verdictOf(planned("authorize"), says([gate()]))!.answer, "noChange");
  assert.equal(verdictOf(planned("authorize"), says([no]))!.answer, "no");
  assert.equal(verdictOf(planned(), says([], { pending: 1 }))!.answer, null);
  assert.equal(verdictOf(planned(), says([], { unavailable: 1 }))!.answer, "unknown");
});

test("una versione installata dice dove gira e che cosa rispose il gate allora", () => {
  const live = release(
    {},
    {
      arrived: [
        { environment: "test", production: false, at: "2026-12-01", current: true },
        { environment: "prod", production: true, at: "2026-12-05", current: true },
      ],
    },
  );
  const was = (x: object) => verdictOf(live, says([gate({ installed: true, ...x })]))!.answer;
  assert.deepEqual(verdictOf(live, says([]))!.place, {
    is: "running",
    environments: ["test", "prod"],
    since: "2026-12-01",
  });
  assert.equal(verdictOf(live, says([], { unavailable: 1 }))!.answer, null);
  assert.equal(was({ recorded: { outcome: "pass" } }), "wasYes");
  assert.equal(was({ recorded: { outcome: "fail" }, accepted: { how: "ignored" } }), "wasNo");
  assert.equal(was({ recorded: { outcome: "fail", overridden: true } }), "wasOverride");
  assert.equal(was({ accepted: { how: "no_decision" } }), "wasNotAsked");
});

test("sostituita, pubblicata e mai installata, annullata", () => {
  const old = release(
    {},
    { arrived: [{ environment: "prod", production: true, at: "2026-12-01", current: false, replaced_by: "2.1" }] },
  );
  assert.deepEqual(verdictOf(old, says([]))!.place, { is: "replaced", environment: "prod", version: "2.1" });
  assert.deepEqual(
    [verdictOf(release(), says([no]))!.place.is, verdictOf(release(), says([no]))!.answer],
    ["waiting", "no"],
  );
  assert.equal(verdictOf(release({ voided: { by: "x" } }), says([])), null);
});
