// Chi decide una campagna tutta insieme (src/pages/campaigns/approval-model.ts).
import { test } from "node:test";
import assert from "node:assert/strict";
import { approvalChoice, approvalReady } from "../src/pages/campaigns/approval-model.ts";

const bodies = [
  { id: "a", name: "Comitato di direzione" },
  { id: "b", name: "Comitato investimenti" },
];

test("the fund's body and the phase that asks for an approval are proposed", () => {
  const now = approvalChoice({}, { bodies, free: true, body: "b", move_to: "Approvazione" });
  assert.deepEqual(now, { decider: "body", id: "b", move_to: "Approvazione" });
  assert.equal(approvalReady(now), true);
});

test("another decider starts empty and keeps the chosen phase", () => {
  const choices = { bodies, free: true, body: "b", move_to: "Approvazione" };
  const person = approvalChoice({ decider: "member", move_to: "" }, choices);
  assert.deepEqual(person, { decider: "member", id: "", move_to: "" });
  assert.equal(approvalReady(person), false);
  assert.equal(approvalReady(approvalChoice({ decider: "self" }, choices)), true);
});

test("without a body only who manages finance can go on", () => {
  const none = { bodies: [], body: "", move_to: "" };
  assert.equal(approvalChoice({}, { ...none, free: true }).decider, "self");
  assert.equal(approvalReady(approvalChoice({}, { ...none, free: false })), false);
});
