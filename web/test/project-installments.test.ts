// Le rate con cui un progetto riceve i soldi dell'anno (pages/projects/installments-model.ts).
import assert from "node:assert/strict";
import test from "node:test";
import type { MoneyYear } from "../src/api/fundsApi.ts";
import { isLate, nextInstallment, splitRest, written } from "../src/pages/projects/installments-model.ts";

const year = (amounts: number[], released = 0): MoneyYear => ({
  year_id: "y",
  can_release: true,
  name: "2027",
  assigned_cents: 20_000_000,
  promised_cents: 0,
  released_cents: 0,
  spent_cents: 0,
  earlier_cents: 0,
  missing_cents: 0,
  installments: amounts.map((amount_cents, i) => ({
    position: i + 1,
    due_on: `2027-0${i + 1}-01`,
    ends_on: `2027-0${i + 1}-20`,
    amount_cents,
    released_at: i < released ? "2027-01-02T10:00:00Z" : null,
    released_by: "",
  })),
});

test("the instalments being written say how much is missing or too much", () => {
  const y = year([8_000_000, 6_000_000, 6_000_000]);
  assert.deepEqual([written(y, {}).missing, written(y, {}).changed], [0, false]);
  assert.equal(written(y, { 3: "50.000" }).missing, 1_000_000);
  assert.equal(written(y, { 3: "70.000" }).missing, -1_000_000);
  assert.equal(written(y, { 3: "" }).amounts[2].amount_cents, 0);
  assert.equal(written(y, { 3: "tanto" }).missing, null);
});

test("splitting leaves what was released alone and always covers the year", () => {
  const y = year([10_000_000, 0, 0, 0], 1);
  const texts = splitRest(y);
  assert.deepEqual(Object.keys(texts), ["2", "3", "4"]);
  assert.equal(written(y, texts).missing, 0);
  assert.equal(written(y, texts).amounts[1].amount_cents, 3_333_300);
});

test("only the first instalment not yet given, and with money, can be released", () => {
  assert.equal(nextInstallment(year([8_000_000, 0, 6_000_000], 1)), 3);
  assert.equal(nextInstallment(year([8_000_000], 1)), undefined);
});

test("an instalment is late only after its period, if it still has money to release", () => {
  const [given, open, empty] = year([5_000_000, 5_000_000, 0], 1).installments;
  assert.deepEqual([isLate(open, "2027-02-20"), isLate(open, "2027-02-21")], [false, true]);
  assert.deepEqual([isLate(given, "2027-12-31"), isLate(empty, "2027-12-31")], [false, false]);
});
