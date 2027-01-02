import assert from "node:assert/strict";
import { test } from "node:test";
import { matchesTerm } from "../src/pages/work/myWorkSearch.ts";

const english = (name: string) => ({ "In corso": "In progress" })[name] ?? name;

test("my work finds the phase as the reader sees it and as it is stored", () => {
  for (const term of ["in progress", "IN CORSO", "web-12", ""])
    assert.ok(matchesTerm(term, "In corso", english, "WEB-12", "Accesso", undefined), term);
  assert.ok(!matchesTerm("done", "In corso", english, "WEB-12", "Accesso", undefined));
});
