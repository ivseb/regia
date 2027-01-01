// Quali domande di soldi in più si mostrano su un lavoro.
import { test } from "node:test";
import assert from "node:assert/strict";
import type { MoneyAsk } from "../src/api/moneyAskApi.ts";
import { asksToShow, asSentence } from "../src/pages/budget/money-asks-model.ts";

const ask = (id: string, status: MoneyAsk["status"]) => ({ id, status }) as MoneyAsk;
const shown = (...items: MoneyAsk[]) => asksToShow(items).map((a) => a.id);

test("only open requests are shown while any are pending", () => {
  assert.deepEqual(shown(ask("a", "submitted"), ask("b", "approved"), ask("c", "to_send")), ["a", "c"]);
});

test("the last decision remains visible when no request is open", () => {
  assert.deepEqual(shown(ask("a", "rejected"), ask("b", "approved")), ["a"]);
});

test("withdrawal hides the request without reviving older ones", () => {
  assert.deepEqual(shown(ask("a", "withdrawn"), ask("b", "approved")), []);
  assert.deepEqual(shown(), []);
});

test("the reason for a stalled budget ends with a period", () => {
  assert.equal(asSentence("manca un firmatario"), "manca un firmatario.");
  assert.equal(asSentence("Manca un firmatario. "), "Manca un firmatario.");
  assert.equal(asSentence("Chi decide ha rinviato: quando?"), "Chi decide ha rinviato: quando?");
  assert.equal(asSentence(""), "");
});
