import { test } from "node:test";
import assert from "node:assert/strict";
import type { Policy } from "../src/api/vulnApi.ts";
import { applyLevel, LEVELS, levelOf } from "../src/lib/vulnLevels.ts";

test("scelto un livello lo si riconosce, e un solo valore cambiato lo rende su misura", () => {
  const p = { soon_days: 7, matrix: {}, second_person: "off", exploited_days: null } as unknown as Policy;
  assert.equal(levelOf(p), null);
  for (const l of LEVELS) {
    const q = applyLevel(p, l);
    assert.equal(levelOf(q), l);
    assert.equal(q.soon_days, 7);
    q.matrix.critical.critical = 99;
    assert.equal(levelOf(q), null);
    assert.equal(levelOf(applyLevel(p, l)), l);
  }
});
