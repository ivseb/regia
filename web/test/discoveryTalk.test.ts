import assert from "node:assert/strict";
import { test } from "node:test";
import type { PictureItem } from "../src/api/discoveryAssistantApi.ts";
import { pictureEntries } from "../src/pages/discovery/pictureItems.ts";
import { changeLabel, findPoints, plainAnswerTo } from "../src/pages/discovery/talk.ts";

const item = (id: string, kind: PictureItem["kind"], over: Partial<PictureItem> = {}): PictureItem => ({
  id,
  kind,
  area: "Oggi",
  text: id,
  cites: [],
  parts: [],
  ...over,
});

test("an answer without AI does what the open entry allows", () => {
  assert.deepEqual(plainAnswerTo(item("c", "conflict"), "ottobre"), {
    do: "decide",
    on: "c",
    title: "c",
    text: "ottobre",
  });
  assert.equal(plainAnswerTo(item("g", "gap"), "sì").do, "answer");
  assert.equal(plainAnswerTo(item("i", "insight"), "no").do, "correct");
});

test("every change says what it will do", () => {
  const items = [item("g", "gap"), item("i", "insight")];
  const change = { on: "", title: "", text: "", who: "" };
  assert.deepEqual(changeLabel({ ...change, do: "ask", who: "Fabio" }, items), ["do.askTo", { who: "Fabio" }]);
  assert.deepEqual(changeLabel({ ...change, do: "decide" }, items), ["do.new"]);
  assert.deepEqual(changeLabel({ ...change, do: "decide", on: "s", was: "giugno" }, items), ["do.redecide"]);
  assert.deepEqual(changeLabel({ ...change, do: "reject", on: "g" }, items), ["do.unneeded"]);
  assert.deepEqual(changeLabel({ ...change, do: "reject", on: "i" }, items), ["do.reject"]);
});

test("a point is found by any of its words", () => {
  const points = [
    { id: "a", text: "Quando si parte?" },
    { id: "b", text: "Chi risponde il sabato sera?" },
  ];
  assert.deepEqual(
    findPoints(points, "SERA chi").map((p) => p.id),
    ["b"],
  );
  assert.equal(findPoints(points, "").length, 2);
});

test("an answered question leaves the ones to ask and stays among the done", () => {
  const all = pictureEntries([item("g1", "gap"), item("g2", "gap", { mark: "done", answer: "il centralino" })]);
  assert.deepEqual(
    all.ask.map((x) => [x.items[0].id, x.done]),
    [
      ["g1", false],
      ["g2", true],
    ],
  );
});
