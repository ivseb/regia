import { test } from "node:test";
import assert from "node:assert/strict";
import { costEffect } from "../src/pages/finance/cost-effect.ts";
import type { WorkMoney } from "../src/api";

const work = (approved: number, left: number) => ({ approved_cents: approved, left_cents: left }) as WorkMoney;

test("una fattura entro l'ordine lo fa scendere e non tocca il resto del budget", () => {
  const e = costEffect(300, work(1000, 0), { open_base_cents: 500 })!;
  assert.deepEqual([e.key, e.tone, e.from, e.to], ["drawsOrder", "ok", 500, 200]);
});

test("oltre l'ordine pesa sul budget solo la differenza", () => {
  assert.deepEqual([costEffect(600, work(1000, 200), { open_base_cents: 500 })!.key], ["overOrder"]);
  const e = costEffect(800, work(1000, 200), { open_base_cents: 500 })!;
  assert.deepEqual([e.key, e.by], ["overBudget", 100]);
});

test("senza ordine si dice quanto resta, quanto si supera, o che non c'è budget", () => {
  assert.deepEqual(
    [costEffect(300, work(1000, 400), undefined)!.key, costEffect(300, work(1000, 400), undefined)!.by],
    ["fits", 100],
  );
  assert.deepEqual(
    [costEffect(500, work(1000, 400), undefined)!.key, costEffect(500, work(1000, 400), undefined)!.by],
    ["overBudget", 100],
  );
  assert.equal(costEffect(500, work(0, -100), undefined)!.key, "noBudget");
  assert.equal(costEffect(500, undefined, undefined), null);
});
