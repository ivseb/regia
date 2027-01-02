// Il racconto di «Inizia da qui»: casi di «chi approva» e argomento di ogni voce dell'elenco completo.
import { test } from "node:test";
import assert from "node:assert/strict";
import { approvalCases, topicOf } from "../src/pages/setup/storyModel.ts";
import type { Fmt } from "../src/pages/whoApproves/model.ts";
import type { ItemKind } from "../src/api/setupApi.ts";

const fmt = (kind: Fmt["kind"]): Fmt => ({
  say: (k, p) => `${k.split(".").pop()}${p ? ` ${Object.values(p).join(" ")}` : ""}`,
  money: (c) => `${c / 100} €`,
  kind,
});
const sign = (...roles: string[]) => roles.map((role) => ({ approvers: [{ role }] }));
const nameOf = (a: { role?: string }) => a.role ?? "?";

test("each threshold says who signs, in order", () => {
  const rules = [
    { when: { amount_lte: 5000 }, steps: sign("sponsor") },
    { when: {}, steps: sign("sponsor", "pmo") },
  ];
  assert.deepEqual(approvalCases(rules, fmt("amount"), nameOf), [
    { when: "fino 50 €", steps: ["sponsor"] },
    { when: "beyond 50 €", steps: ["sponsor", "pmo"] },
  ]);
});

test("thresholds with the same signatures become a single case", () => {
  const rules = [
    { when: { risk_lte: 9 }, steps: sign("owner") },
    { when: { risk_gt: 9 }, steps: sign("owner") },
  ];
  assert.deepEqual(approvalCases(rules, fmt("risk"), nameOf), [{ when: "", steps: ["owner"] }]);
  assert.deepEqual(approvalCases([], fmt("none"), nameOf), []);
});

test("a phase gate without signatures says so, instead of saying that nobody signs", () => {
  const rules = [
    { when: { if: "project_size: Piccola" }, steps: [], automatic: true },
    { when: {}, steps: sign("sponsor") },
  ];
  const phases: Fmt = { ...fmt("none"), ifText: (src) => src };
  assert.deepEqual(
    approvalCases(rules, phases, nameOf).map((c) => c.steps),
    [["short"], ["sponsor"]],
  );
});

test("every item of the full list has its topic", () => {
  const fields = { request: ["Obiettivi"], project: ["Metodologia"] };
  const topic = (kind: ItemKind, key: string, name = key) => topicOf({ kind, key, name, state: "new" }, fields);
  assert.equal(topic("field", "obiettivi", "Obiettivi"), "request");
  assert.equal(topic("field", "methodology", "Metodologia"), "project");
  assert.equal(topic("field", "x", "Altro campo"), "other");
  assert.equal(topic("process", "change_request_standard"), "project");
  assert.equal(topic("process", "change_standard"), "release");
  assert.equal(topic("type", "business_request"), "request");
  assert.equal(topic("type", "incident"), "risk");
  assert.equal(topic("body", "cab"), "people");
  assert.equal(topic("setting", "budget_tranches"), "other");
});
