import assert from "node:assert/strict";
import { test } from "node:test";
import type { PictureItem } from "../src/api/discoveryAssistantApi.ts";
import { countOf, firstGroup, nextEntry, pictureEntries } from "../src/pages/discovery/pictureItems.ts";
import { buttonName, composeMessage, firstName, toggleQuestion } from "../src/pages/discovery/pictureMessage.ts";

const item = (id: string, over: Partial<PictureItem> = {}): PictureItem => ({
  id,
  kind: "known",
  area: "Oggi",
  text: id,
  cites: [],
  parts: [],
  ...over,
});

const ids = (list: { id: string }[]) => list.map((x) => x.id);

test("the picture counts what is waiting and keeps the rest below", () => {
  const all = pictureEntries([
    item("c1", { kind: "conflict", mark: "done" }),
    item("c2", { kind: "conflict" }),
    item("i1", { kind: "insight", mark: "dropped" }),
    item("i2", { kind: "insight", mark: "kept" }),
    item("a"),
    item("b", { area: "Costi" }),
    item("c", { mark: "done" }),
    item("d", { mark: "dropped" }),
  ]);
  assert.deepEqual(ids(all.decide), ["c2", "c1"]);
  assert.deepEqual([countOf(all.decide), countOf(all.confirm), countOf(all.ask), countOf(all.known)], [1, 0, 0, 4]);
  // Una deduzione confermata si legge fra le cose che si sanno, sotto il suo argomento.
  assert.deepEqual(
    all.known.map((x) => [x.title, ids(x.items)]),
    [
      ["Oggi", ["i2", "a", "c"]],
      ["Costi", ["b"]],
    ],
  );
  assert.equal(firstGroup(all), "decide");
  assert.equal(firstGroup(pictureEntries([item("a")])), "known");
});

test("a confirmed insight waits again only when there is a newer version to look at", () => {
  const all = pictureEntries([
    item("i1", { kind: "insight", mark: "kept" }),
    item("i2", { kind: "insight", mark: "kept", newer: { text: "Più precisa" } }),
  ]);
  assert.deepEqual(
    all.confirm.map((x) => [x.id, x.done]),
    [
      ["i2", false],
      ["i1", true],
    ],
  );
  assert.equal(countOf(all.confirm), 1);
  // Finché nessuno sceglie, fra le cose che si sanno resta la frase confermata.
  assert.deepEqual(ids(all.known[0].items), ["i1", "i2"]);
});

test("questions are gathered by person, with the unknown ones last", () => {
  const gap = (id: string, who?: string, over: Partial<PictureItem> = {}) => item(id, { kind: "gap", who, ...over });
  const { ask } = pictureEntries([
    gap("g1"),
    gap("g2", "Marta", { new: true }),
    gap("g3", "marta "),
    gap("g4", "Luca", { mark: "asked" }),
    gap("g5", "Marta", { mark: "dropped" }),
  ]);
  assert.deepEqual(
    ask.map((x) => [x.title, ids(x.items), x.done, x.fresh]),
    [
      ["Marta", ["g2", "g3"], false, true],
      ["", ["g1"], false, false],
      ["Luca", ["g4"], true, false],
      ["g5", ["g5"], true, false],
    ],
  );
  assert.equal(countOf(ask), 3);
});

test("closing an entry opens the one below, then the first left", () => {
  const { confirm } = pictureEntries(["a", "b", "c"].map((id) => item(id, { kind: "insight" })));
  assert.deepEqual([nextEntry(confirm, "a"), nextEntry(confirm, "c")], ["b", "a"]);
  assert.equal(nextEntry(confirm.slice(0, 1), "a"), undefined);
});

test("a message greets people by name and keeps hand-made changes when a question goes", () => {
  assert.deepEqual(
    ["Marta Riva", "Marta (Digitale)", "Ufficio Sinistri", "I tecnici", "Chi segue il processo", ""].map(firstName),
    ["Marta", "Marta", "", "", "", ""],
  );
  const text = composeMessage("Ciao Marta,", "mi serve sapere:", ["Uno?", "Due?"], "Grazie!");
  assert.equal(text, "Ciao Marta,\nmi serve sapere:\n- Uno?\n- Due?\nGrazie!");
  const edited = text.replace("Grazie!", "A domani");
  assert.equal(toggleQuestion(edited, "Uno?", false), "Ciao Marta,\nmi serve sapere:\n- Due?\nA domani");
  assert.equal(toggleQuestion(edited, "Tre?", true), edited.replace("A domani", "- Tre?\nA domani"));
  assert.equal(toggleQuestion(edited, "Due?", true), edited);
});

test("the ask button names whoever knows only when the name reads well there", () => {
  assert.equal(buttonName("Fabio Quaranti"), "Fabio Quaranti");
  assert.equal(buttonName("Ufficio legale"), "Ufficio legale");
  assert.equal(buttonName("Ilaria Conti"), "Ilaria Conti");
  assert.equal(buttonName("I tecnici"), "");
  assert.equal(buttonName("L’ufficio legale"), "");
  assert.equal(buttonName("Persone che si occupano dei collegamenti fra i sistemi"), "");
});
