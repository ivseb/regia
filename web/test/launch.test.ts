import test from "node:test";
import assert from "node:assert/strict";
import { suggest, template, toggleGoal, type Plan } from "../src/pages/setup/launch.ts";

const p: Plan = { sector: "general", size: "small", level: "basic", access: "local", modules: ["demand"], step: 0 };
test("La guida propone solo attività richieste e conserva le dipendenze", () => {
  assert.deepEqual(suggest(p), ["demand"]);
  assert.deepEqual(toggleGoal([], "discovery"), ["discovery"]);
  assert.deepEqual(toggleGoal(["work"], "continuity"), ["work", "architecture", "continuity"]);
  assert.deepEqual(toggleGoal(["architecture", "continuity"], "architecture"), ["architecture", "continuity"]);
  assert.deepEqual(p.modules, ["demand"]);
  assert.equal(template({ ...p, modules: ["work"] }), undefined);
});
test("I modelli di avvio tengono conto di settore, complessità e perimetro", () => {
  const enterprise: Plan = { ...p, size: "large", level: "company" };
  const regulated: Plan = { ...enterprise, level: "regulated" };
  const finance: Plan = { ...regulated, sector: "finance" };
  for (const [plan, key] of [
    [enterprise, "demand_project"],
    [regulated, "regulated_sdlc"],
    [finance, "bank_insurance"],
  ] as const) {
    assert.equal(template({ ...plan, modules: suggest(plan) }), key);
  }
  assert.equal(template({ ...finance, modules: ["work", "knowledge"] }), undefined);
});
