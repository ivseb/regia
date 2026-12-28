import assert from "node:assert/strict";
import { test } from "node:test";
import type { Lead, Material, Need, Topic } from "../src/api/discoveryNotebookApi.ts";
import { findRendered, markQuotes } from "../src/pages/discovery/quotes.ts";
import {
  byState,
  childLeads,
  documentRows,
  draftFrom,
  noteRest,
  noteTitle,
  numbered,
  todayItems,
} from "../src/pages/discovery/today.ts";

const now = new Date(2027, 0, 12, 10, 0).getTime();
const at = (day: number, hour: number) => new Date(2027, 0, day, hour).toISOString();
const material = (source_id: string, held_at: string | null, more: Partial<Material> = {}): Material => ({
  source_id,
  topic_id: "",
  meeting_id: "",
  held_at,
  people: "Sara Villa",
  area: "",
  questions: [],
  file_name: "",
  file_size: 0,
  rev: 1,
  ...more,
});
const lead = (id: string, state: Lead["state"], more: Partial<Lead> = {}): Lead => ({
  id,
  topic_id: "t",
  parent_id: "",
  kind: "person",
  title: id,
  note: "",
  suggested_by: "",
  state,
  waiting_since: null,
  rev: 1,
  name: "",
  at: at(1, 9),
  ...more,
});
const topic = (id: string, state: Topic["state"], position: number): Topic => ({
  id,
  title: id,
  known: "",
  state,
  cites: [],
  position,
  rev: 1,
  name: "",
  at: at(1, 9),
});
const meeting = (id: string, excerpt?: string) => ({ id, kind: "interview", title: id, excerpt });
const kinds = (book: Parameters<typeof todayItems>[0]) => todayItems(book, now).map((x) => x.kind + ":" + x.id);

test("today lists close meetings, past meetings without notes, late answers and pending choices", () => {
  const book = {
    topics: [topic("scelta", "undecided", 1), topic("chiara", "clear", 2)],
    leads: [
      lead("tardi", "waiting", { waiting_since: at(3, 23) }),
      lead("recente", "waiting", { waiting_since: at(11, 9) }),
      lead("fatta", "done"),
    ],
    materials: [
      material("oggi", at(12, 15), {
        questions: [
          { text: "a", done: true },
          { text: "b", done: false },
        ],
      }),
      material("domani", at(13, 9)),
      material("lontano", at(20, 9)),
      material("vuoto", at(8, 9)),
      material("scritto", at(8, 9)),
      material("trascritto", at(7, 9)),
      material("call", null, { meeting_id: "trascritto" }),
    ],
    sources: [
      ...["oggi", "domani", "lontano", "vuoto", "trascritto"].map((x) => meeting(x)),
      meeting("scritto", "Note prese"),
      { id: "call", kind: "minutes", title: "call.vtt", excerpt: "Testo" },
    ],
  };
  assert.deepEqual(kinds(book), ["notes:vuoto", "meeting:oggi", "meeting:domani", "waiting:tardi", "undecided:scelta"]);
  const items = todayItems(book, now);
  assert.equal(items[1].kind === "meeting" && items[1].meeting.questions, 1);
  assert.equal(items[3].kind === "waiting" && items[3].days, 9);
});

test("a meeting already held today and written up is no longer to do", () => {
  const book = { topics: [], leads: [], materials: [material("m", at(12, 8))], sources: [meeting("m", "Scritto")] };
  assert.deepEqual(kinds(book), []);
  assert.deepEqual(kinds({ ...book, sources: [meeting("m")] }), ["meeting:m"]);
});

test("topics put pending choices first and keep the chosen order within a state", () => {
  const list = [topic("c", "clear", 1), topic("b", "open", 3), topic("a", "open", 2), topic("d", "undecided", 4)];
  assert.deepEqual(
    byState(list).map((x) => x.id),
    ["d", "a", "b", "c"],
  );
});

test("a lead whose parent was deleted goes back among the first ones", () => {
  const list = [lead("figlia", "todo", { parent_id: "madre" }), lead("vicolo", "dead"), lead("madre", "done")];
  assert.deepEqual(
    childLeads(list, "").map((l) => l.id),
    ["madre", "vicolo"],
  );
  assert.deepEqual(
    childLeads(list, "madre").map((l) => l.id),
    ["figlia"],
  );
  assert.deepEqual(
    childLeads(list.slice(0, 2), "").map((l) => l.id),
    ["figlia", "vicolo"],
  );
});

test("a note is titled by its first line, not repeated in the list", () => {
  assert.equal(noteTitle("  Idee sulle urgenze\nForse basta un tetto."), "Idee sulle urgenze");
  assert.equal(noteTitle("a".repeat(120)).length, 90);
  assert.equal(noteRest("Idee sulle urgenze\nForse  basta un tetto.", "Idee sulle urgenze"), "Forse basta un tetto.");
  assert.equal(noteRest("Testo del documento", "Contratto"), "Testo del documento");
  assert.equal(noteRest("Dubbi sui permessi\nChi modifica?", "Dubbi"), "Dubbi sui permessi Chi modifica?");
  const long = noteTitle("parola ".repeat(20));
  assert.equal(noteRest("parola ".repeat(20) + "\nIl resto.", long), "Il resto.");
  assert.equal(noteRest("parola ".repeat(40), "Titolo"), "parola ".repeat(22).trim() + "…");
});

const need = (id: string, topic_id: string): Need => ({
  id,
  topic_id,
  text: "Serve " + id,
  note: "",
  rev: 1,
  name: "",
  at: "",
});

test("document needs are numbered across topics in their chosen order", () => {
  const rows = documentRows(
    [topic("b", "open", 2), topic("a", "clear", 1)],
    [need("1", "b"), need("2", "a"), need("3", "a")],
  );
  assert.deepEqual(
    rows.map((r) => [r.topic.id, r.first, r.needs.map((n) => n.id)]),
    [
      ["a", 1, ["2", "3"]],
      ["b", 3, ["1"]],
    ],
  );
});

test("a request draft takes the text and sources of the chosen topics only", () => {
  const topics = [
    { ...topic("a", "clear", 1), known: "Testo A", cites: ["s:1", "t:2"] },
    { ...topic("b", "open", 2), known: "Testo B", cites: ["s:1"] },
    { ...topic("c", "open", 3), known: "Testo C", cites: ["u:1"] },
  ];
  assert.deepEqual(draftFrom(topics, [need("1", "a"), need("2", "b")], "Obiettivo"), {
    title: "a",
    body: "Obiettivo\n\nTesto A\n\nTesto B",
    requirements: ["Serve 1", "Serve 2"],
    needs: ["1", "2"],
    evidence: ["s:1", "t:2"],
  });
  assert.equal(draftFrom([topic("a", "open", 1)], [need("1", "a")], "Obiettivo").body, "Obiettivo");
  assert.equal(draftFrom(topics, [{ ...need("1", "a"), text: "x".repeat(400) }], "").title.length, 160);
});

test("frasi citate: si ritrovano nel testo anche con a capo diversi, senza sovrapporsi", () => {
  const body = "00:12 Marta: se la riscrive\n  qualcun altro non la riconosco (mai).\nPoi basta.";
  const pieces = markQuotes(body, ["riscrive qualcun altro non", "altro non la riconosco (mai).", "non c'è", ""]);
  assert.equal(pieces.map((p) => p.text).join(""), body);
  assert.deepEqual(
    pieces.filter((p) => p.quote).map((p) => p.text),
    ["riscrive\n  qualcun altro non"],
  );
  assert.deepEqual(markQuotes("", ["x"]), []);
});

test("per te oggi: le proposte da controllare portano alla fonte", () => {
  const sources = [{ id: "s1", kind: "minutes", title: "Call" }];
  const readings = [
    { source_id: "s1", pending: 2 },
    { source_id: "sparita", pending: 1 },
  ];
  assert.deepEqual(todayItems({ topics: [], leads: [], materials: [], sources, readings }, now), [
    { kind: "findings", id: "s1", title: "Call", pending: 2 },
  ]);
});

test("sources with the same name are told apart by arrival order", () => {
  const source = (id: string, hour: number, name: string) => ({ id, at: at(5, hour), name });
  const names = numbered(
    [
      source("b", 11, "un verbale, 5 gennaio"),
      source("c", 9, "Finanza, 5 gennaio"),
      source("a", 10, "un verbale, 5 gennaio"),
    ],
    (name, number) => `${name} (${number})`,
  );
  assert.deepEqual(Object.fromEntries(names), {
    a: "un verbale, 5 gennaio (1)",
    b: "un verbale, 5 gennaio (2)",
    c: "Finanza, 5 gennaio",
  });
});

test("frasi citate da un file Markdown: si ritrovano nel testo impaginato, senza segni e senza a capo", () => {
  // Come si legge la pagina quando due voci di un elenco stanno una dopo l'altra.
  const shown = "dubbiversioni vecchie: CHI LO DECIDE <- Fabio aspettasenza campo: Noemi sì";
  const at = (quote: string) => {
    const f = findRendered(shown, quote);
    return f && shown.slice(f.from, f.to);
  };
  assert.equal(at("- **versioni vecchie: CHI LO DECIDE** <- Fabio"), "versioni vecchie: CHI LO DECIDE <- Fabio");
  assert.equal(at("Fabio aspetta\n- senza campo"), "Fabio aspettasenza campo");
  assert.equal(at("mai scritto"), undefined);
  assert.equal(at(" ** "), undefined);
});
