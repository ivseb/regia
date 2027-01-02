import assert from "node:assert/strict";
import { test } from "node:test";
import type { Item } from "../src/api/vulnApi";
import { nextOffset, problemsOf, type ProblemPage } from "../src/pages/suppliers/problemPages.ts";

const all = Array.from({ length: 350 }, (_, i) => ({ id: `v${i}` }) as Item);
const page = (offset: number): ProblemPage => ({ items: all.slice(offset, offset + 50), total: all.length });

test("every problem can be reached, past the two hundred the server gives at once", () => {
  const pages = [page(0)];
  for (let next = nextOffset(pages); next !== undefined; next = nextOffset(pages)) pages.push(page(next));
  assert.equal(problemsOf(pages).items.length, 350);
  assert.equal(problemsOf(pages).total, 350);
});

test("a problem that moved between two pages shows once, and an empty page ends the list", () => {
  const moved = [page(0), { items: [all[49], all[50]], total: 350 }];
  assert.equal(problemsOf(moved).items.length, 51);
  assert.equal(nextOffset([page(0), { items: [], total: 350 }]), undefined);
  assert.deepEqual(problemsOf([]), { items: [], total: 0 });
});
