import assert from "node:assert/strict";
import test from "node:test";
import { intentPatch } from "../src/pages/discovery/intentPatch.ts";
import type { Head } from "../src/pages/discovery/model.ts";

const head = (x: Partial<Head>) =>
  ({ title: "Nome", goal: "Problema", title_by: "person", goal_by: "person", ...x }) as Head;

test("only what the person changed is sent", () => {
  const base = { title: "Nome", goal: "Problema" };
  assert.deepEqual(intentPatch({ title: " Altro ", goal: "Problema" }, base, head({})), {
    title: "Altro",
    goal: undefined,
  });
  assert.deepEqual(intentPatch(base, base, head({})), { title: undefined, goal: undefined });
});

test("a proposal that arrives while writing is not overwritten by the text left untouched", () => {
  const base = { title: "Prime parole…", goal: "" };
  const now = head({ title: "Nome di Regia", goal: "Problema di Regia", title_by: "ai", goal_by: "ai" });
  assert.deepEqual(intentPatch({ title: "Prime parole…", goal: "Il mio" }, base, now), {
    title: undefined,
    goal: "Il mio",
  });
});

test("keeping a proposal sends it, so that it becomes the person's", () => {
  const now = head({ title_by: "ai" });
  assert.deepEqual(intentPatch(now, now, now), { title: "Nome", goal: undefined });
});
