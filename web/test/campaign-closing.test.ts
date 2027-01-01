// Che cosa resta a metà chiudendo la campagna (pages/campaigns/closing-model.ts).
import assert from "node:assert/strict";
import test from "node:test";
import type { InventoryEntry } from "../src/api/campagnaApi.ts";
import { closingGaps } from "../src/pages/campaigns/closing-model.ts";

const entry = (key: string, p: Partial<InventoryEntry> = {}): InventoryEntry => ({
  position: 1,
  id: key,
  key,
  title: key,
  state: "Candidata",
  group: null,
  group_label: "",
  subgroup: null,
  subgroup_label: "",
  mandatory: false,
  score: 50,
  asked_cents: 100,
  amount_cents: 100,
  later_asked_cents: 0,
  later_cents: 0,
  note: "",
  decided: false,
  paid_by: "",
  amount_source: "written_budget",
  cumulative_cents: 100,
  inside: true,
  ranked: true,
  not_now: false,
  estimate_low_cents: 80,
  estimate_high_cents: 100,
  estimate_check: "verified",
  below_min: false,
  ...p,
});

const found = (...items: InventoryEntry[]) => closingGaps(items).map((g) => [g.kind, ...g.items.map((i) => i.key)]);

test("a finished race has nothing left half done", () => {
  const out = { inside: false, not_now: true, amount_cents: 0, amount_source: "estimate_high", note: "Dopo" } as const;
  assert.deepEqual(found(entry("A"), entry("B", { amount_cents: 60, note: "Le foto" }), entry("C", out)), []);
  // Chi è pagato dal suo reparto non è in gara.
  assert.deepEqual(found(entry("D", { ranked: false, paid_by: "IT", amount_source: "estimate_high" })), []);
});

test("what is missing is listed by name", () => {
  assert.deepEqual(
    found(
      entry("A", { amount_source: "estimate_high", amount_cents: 60 }),
      entry("B", { inside: false }),
      entry("C", { inside: false, amount_source: "none", asked_cents: 0, amount_cents: 0 }),
      entry("D", { ranked: false, state: "Bozza" }),
    ),
    [
      ["noBudget", "A"],
      ["noReason", "A"],
      ["beyond", "B"],
      ["noEstimate", "C"],
      ["notRanked", "D"],
    ],
  );
});

test("an amount under the minimum and an unverified estimate are warnings, not for who gets nothing", () => {
  const short = { amount_cents: 60, below_min: true, note: "Le foto" };
  assert.deepEqual(
    found(
      entry("A", short),
      entry("B", { estimate_check: "unverified" }),
      entry("C", { estimate_check: "changed" }),
      // Niente soldi adesso, soldi già approvati, nessuno che verifichi le stime: non c'è niente da controllare.
      entry("D", { inside: false, not_now: true, amount_cents: 0, note: "Dopo", estimate_check: "unverified" }),
      entry("E", { ...short, decided: true, estimate_check: "unverified" }),
      entry("F", { estimate_check: undefined }),
    ),
    [
      ["belowMin", "A"],
      ["unverified", "B", "C"],
    ],
  );
});
