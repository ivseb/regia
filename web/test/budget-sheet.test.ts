// Il budget scritto nella richiesta: i soldi dell'area mentre si scrive (pages/budget/sheet-model.ts).
import assert from "node:assert/strict";
import test from "node:test";
import type { SheetArea } from "../src/api/budgetSheetApi.ts";
import {
  areaView,
  beyondDecision,
  laterAmounts,
  linesTotal,
  newLine,
  proposedPayer,
  setLaterCount,
  startLines,
  wonFund,
  type LineText,
} from "../src/pages/budget/sheet-model.ts";

const area = (p: Partial<SheetArea> = {}): SheetArea => ({
  id: "a",
  name: "Sviluppo",
  kind: "unit",
  fund_id: "",
  propose_over_cents: null,
  own: false,
  promised_cents: 0,
  period_id: "p",
  period: "2027",
  start_date: "2027-01-01",
  end_date: "2027-12-31",
  proposed: true,
  allocated_cents: 37_000_000,
  divided_cents: 0,
  taken_cents: 33_000_000,
  taken: [{ key: "DEM-1", title: "App", cents: 33_000_000 }],
  pending_cents: 0,
  asked_cents: 0,
  ask_who: "Marta",
  ...p,
});
const line = (amount: string, p: Partial<LineText> = {}): LineText => ({ category: "c", amount, note: "", ...p });

test("what is missing is what has to be asked, less what was already asked", () => {
  const v = areaView(area(), [line("60.000")]);
  assert.equal(v.left, -2_000_000);
  assert.equal(v.toAsk, 2_000_000);
  assert.equal(areaView(area({ asked_cents: 1_500_000 }), [line("60.000")]).toAsk, 500_000);
  assert.equal(areaView(area({ asked_cents: 9_000_000 }), [line("60.000")]).toAsk, 0);
  assert.equal(areaView(area(), [line("40.000")]).left, 0);
});

test("the rows always add up to what the server counts", () => {
  const taken = [5, 4, 3, 2, 1].map((n) => ({ key: `D-${n}`, title: `L${n}`, cents: n * 1_000_000 }));
  // Il server conta anche un budget dello stesso lavoro, che non ha un nome suo da mostrare.
  const v = areaView(area({ divided_cents: 2_000_000, taken_cents: 15_500_000, taken }), []);
  assert.deepEqual(
    v.rows.map((r) => [r.kind, r.cents, r.count]),
    [
      ["divided", 2_000_000, undefined],
      ["taken", 5_000_000, undefined],
      ["taken", 4_000_000, undefined],
      ["taken", 3_000_000, undefined],
      ["others", 3_500_000, 2],
    ],
  );
  assert.equal(37_000_000 - v.rows.reduce((s, r) => s + r.cents, 0), v.left);
});

test("a restricted piece of work never shows its title", () => {
  const taken = [{ key: "", title: "", restricted: true, cents: 1_000_000 }];
  assert.deepEqual(areaView(area({ taken_cents: 1_000_000, taken }), []).rows, [
    { kind: "restricted", cents: 1_000_000 },
  ]);
});

test("a line outside the period does not weigh on the area", () => {
  const q1 = area({ start_date: "2027-01-01", end_date: "2027-03-31" });
  const v = areaView(q1, [
    line("1.000", { period: "2027-05-01" }),
    line("2.000", { period: "2027-03-01" }),
    line("500"),
  ]);
  assert.equal(v.mine, 250_000);
});

test("other waiting requests are a warning only when they do not all fit", () => {
  assert.equal(areaView(area({ pending_cents: 3_000_000 }), [line("10.000")]).crowded, false);
  assert.equal(areaView(area({ pending_cents: 3_000_001 }), [line("10.000")]).crowded, true);
});

test("the budget is ready only with every amount readable and every category chosen", () => {
  assert.equal(linesTotal([line("60.000"), line("")]).ready, false);
  assert.equal(linesTotal([line("sessanta")]).ready, false);
  assert.equal(linesTotal([line("0")]).ready, false);
  assert.equal(linesTotal([line("60.000", { category: "" })]).ready, false);
  assert.deepEqual(linesTotal([line("60.000"), line("1.500,50")]), {
    cents: 6_150_050,
    later: [],
    all: 6_150_050,
    ready: true,
  });
});

test("a new line asks for its category, unless there is only one", () => {
  const two = [
    { id: "x", name: "Hardware" },
    { id: "y", name: "Consulenze" },
  ];
  assert.equal(newLine(two).category, "");
  assert.equal(newLine(two.slice(0, 1)).category, "x");
  assert.equal(startLines({ budget: null, categories: two }).length, 1);
});

test("a budget over more years asks something in the first one and counts each year apart", () => {
  const lines = setLaterCount([line("100.000"), line("")], 2);
  lines[1].later = ["40.000", ""];
  assert.deepEqual(linesTotal(lines), { cents: 10_000_000, later: [4_000_000, 0], all: 14_000_000, ready: true });
  assert.deepEqual(laterAmounts(lines[1]), [
    { offset: 1, amount_cents: 4_000_000 },
    { offset: 2, amount_cents: 0 },
  ]);
  assert.equal(linesTotal(setLaterCount([line(""), line("")], 1)).ready, false);
});

test("the fund is proposed for what costs more than its threshold, the unit of the request for the rest", () => {
  const own = area({ id: "own", own: true });
  const fund = area({ id: "fund", kind: "fund", propose_over_cents: 5_000_000 });
  const strategic = area({ id: "strategic", kind: "fund", propose_over_cents: 50_000_000 });
  const all = [own, area({ id: "other" }), fund, strategic];
  assert.equal(proposedPayer(all, 5_000_000)?.id, "own");
  assert.equal(proposedPayer(all, 5_000_001)?.id, "fund");
  assert.equal(proposedPayer(all, 60_000_000)?.id, "strategic");
  assert.equal(proposedPayer([own], 60_000_000)?.id, "own");
});

test("money promised in earlier years is no longer free", () => {
  const v = areaView(area({ taken_cents: 0, taken: [], promised_cents: 7_000_000 }), []);
  assert.equal(v.left, 30_000_000);
  assert.deepEqual(v.rows, [{ kind: "promised", cents: 7_000_000 }]);
});

test("a budget written after the campaign starts from what was decided", () => {
  const decided = {
    campaign_id: "k",
    campaign: "Campagna 2027",
    fund_id: "f",
    inside: true,
    amount_cents: 4_000_000,
    later_cents: 0,
    asked_cents: 6_000_000,
    note: "",
  };
  const start = (d: typeof decided | null) =>
    startLines({ budget: null, categories: [{ id: "c", name: "C" }], decided: d });
  assert.equal(linesTotal(start(decided)).cents, 4_000_000);
  assert.equal(linesTotal(start({ ...decided, later_cents: 1_000_000 })).all, 5_000_000);
  assert.equal(start({ ...decided, inside: false, amount_cents: 0 })[0].amount, "");
  assert.equal(start(null)[0].amount, "");
  assert.equal(beyondDecision(decided, 6_000_000), 2_000_000);
  assert.equal(beyondDecision(decided, 3_000_000), 0);
  assert.equal(beyondDecision(null, 3_000_000), 0);
  // Ridotta sotto la soglia del fondo, la paga comunque chi le ha dato i soldi.
  const areas = [area({ own: true }), area({ id: "x", kind: "fund", fund_id: "f", propose_over_cents: 5_000_000 })];
  assert.equal(proposedPayer(areas, 4_000_000)?.id, "a");
  assert.equal(wonFund({ areas, decided })?.id, "x");
  assert.equal(wonFund({ areas, decided: null }), undefined);
});
