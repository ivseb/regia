import assert from "node:assert/strict";
import { test } from "node:test";
import { nextSort, sortDir, sortRows, validSort } from "../src/lib/sorting.ts";

test("a header goes first way, other way, back to the start", () => {
  assert.equal(nextSort(undefined, "late", "desc"), "-late");
  assert.equal(nextSort("-late", "late", "desc"), "late");
  assert.equal(nextSort("late", "late", "desc"), undefined);
  assert.equal(nextSort("title", "late"), "late");
  assert.equal(nextSort("-late", "late"), undefined);
  assert.equal(sortDir("-late", "late"), "desc");
  assert.equal(sortDir("late", "latest"), undefined);
});

test("an address can only name the columns on offer", () => {
  assert.equal(validSort("-title", ["title"]), "-title");
  assert.equal(validSort("--title", ["title"]), undefined);
  assert.equal(validSort("email", ["title"]), undefined);
  assert.equal(validSort(7, ["title"]), undefined);
});

test("rows without the value stay last both ways, ties keep the starting order", () => {
  const rows = [
    { id: "a", score: 4, due: "2026-02-01" },
    { id: "b", score: null, due: null },
    { id: "c", score: 12, due: null },
    { id: "d", score: 4, due: "2026-01-01" },
    { id: "e", score: 0, due: "2026-03-01" },
  ];
  const columns = {
    score: (r: (typeof rows)[number]) => [r.score],
    both: (r: (typeof rows)[number]) => [r.score, r.due],
    id: (r: (typeof rows)[number]) => [r.id],
  };
  const ids = (sort?: string) =>
    sortRows(rows, sort, columns)
      .map((r) => r.id)
      .join("");
  assert.equal(ids(), "abcde");
  assert.equal(ids("unknown"), "abcde");
  assert.equal(ids("score"), "eadcb");
  assert.equal(ids("-score"), "cadeb");
  assert.equal(ids("both"), "edacb");
  assert.equal(ids("-id"), "edcba");
  assert.equal(rows[0].id, "a");
});

test("numbers inside a key sort as numbers", () => {
  const keys = ["RSK-10", "RSK-9", "RSK-100"];
  assert.deepEqual(sortRows(keys, "key", { key: (k) => [k] }), ["RSK-9", "RSK-10", "RSK-100"]);
});
