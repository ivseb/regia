import assert from "node:assert/strict";
import { test } from "node:test";
import type { ChatAnswer, PictureItem, Reply } from "../src/api/discoveryAssistantApi.ts";
import { hasReply, repliesElsewhere, replyOn, replyState } from "../src/pages/discovery/talk.ts";

const reply = (item: string, over: Partial<ChatAnswer> = {}): Reply => ({
  item,
  chat: "chat-" + item,
  exchange: {
    seq: 1,
    question: "ottobre",
    at: "",
    answer: { text: "", found: true, cites: [], read: [], skipped: 0, next: [], cost: 0, ...over },
  },
});
const item = (id: string, over: Partial<PictureItem> = {}): PictureItem => ({
  id,
  kind: "gap",
  area: "",
  text: id,
  cites: [],
  parts: [],
  ...over,
});

test("a reply waits for the AI, for the person, or for nobody", () => {
  assert.equal(replyState(reply("a", { state: "running" })), "running");
  assert.equal(replyState(reply("a", { state: "failed" })), "failed");
  assert.equal(replyState(reply("a")), "ready");
  assert.equal(replyState(reply("a", { closed: true, saved: [] })), undefined);
  assert.equal(replyState(reply("a", { closed: true, saved: [{ do: "answer", on: "a" }] })), undefined);
  assert.equal(replyState(reply("a", { closed: true, saved: [{ do: "decide", text: "Kotlin" }] })), "left");
});

test("a closed reply is not found again on its entry", () => {
  const closed = reply("a", { closed: true, saved: [] });
  assert.equal(replyOn([closed], "a"), undefined);
  assert.equal(hasReply([closed, reply("b")], "b"), true);
  assert.equal(hasReply([reply("a", { closed: true, saved: [{ do: "note", text: "x" }] })], "a"), false);
});

test("only open entries that are not on screen are pointed out", () => {
  const replies = [reply("a", { state: "running" }), reply("b"), reply("c"), reply("gone")];
  const items = [item("a"), item("b"), item("c", { mark: "done" })];
  assert.deepEqual(
    repliesElsewhere(replies, items, ["b"]).map((x) => [x.item.id, x.state]),
    [["a", "running"]],
  );
});
