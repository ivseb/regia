// Test della traduzione tra filtri visuali (chip) e query testuale: `pnpm test`.
import { test } from "node:test";
import assert from "node:assert/strict";
import {
  addClause,
  clausesOf,
  formatQuery,
  parseQuery,
  replaceClause,
  sameValue,
  setClause,
  sortOf,
  typedValue,
  withLabel,
  withoutPartAt,
  withSort,
} from "../src/views/filters.ts";
import { parseAmount } from "../src/lib/money.ts";

test("clausole, ordinamento e testo libero si separano e si ricompongono", () => {
  const q =
    'tipo: application fase: aperta, "In produzione" -assegnatario: me aggiornata: -7g..oggi pagamenti urgenti ordina per: titolo desc';
  const parts = parseQuery(q);
  assert.deepEqual(
    parts.map((p) => p.kind),
    ["clause", "clause", "clause", "clause", "text", "sort"],
  );
  const c = clausesOf(q);
  assert.deepEqual(c[1], { kind: "clause", field: "fase", neg: false, values: ["aperta", '"In produzione"'] });
  assert.equal(c[2].neg, true);
  assert.equal(c[2].field, "assegnatario");
  assert.deepEqual(c[3].values, ["-7g..oggi"]);
  assert.equal(parts[4].kind === "text" && parts[4].raw, "pagamenti urgenti");
  assert.equal(formatQuery(parts), q);
});

test("operatori separati dal valore, campi con virgolette, valori in alternativa", () => {
  const c = clausesOf('"data go-live": >= 2026-01-01 stima: > 5 fase: Triage oppure fase: Bozza');
  assert.equal(c[0].field, "data go-live");
  assert.deepEqual(c[0].values, [">= 2026-01-01"]);
  assert.deepEqual(c[1].values, ["> 5"]);
  assert.deepEqual(c[2].values, ["Triage", "Bozza"]); // campo ripetuto = un solo chip
  assert.equal(formatQuery(parseQuery('"data go-live": >= 2026-01-01')), '"data go-live": >= 2026-01-01');
});

test("un chip cambia solo la sua clausola", () => {
  const q = "tipo: impact fase: Aperto testo libero ordina per: aggiornata desc";
  assert.equal(
    setClause(q, "fase", ["Chiuso", "In corso"]),
    'tipo: impact fase: Chiuso, "In corso" testo libero ordina per: aggiornata desc',
  );
  assert.equal(
    setClause(q, "assegnatario", ["me"]),
    "tipo: impact fase: Aperto testo libero assegnatario: me ordina per: aggiornata desc",
  );
  assert.equal(setClause(q, "fase", []), "tipo: impact testo libero ordina per: aggiornata desc");
  assert.equal(setClause("tipo: x", "fase", ["In produzione"]), 'tipo: x fase: "In produzione"');
  assert.equal(
    replaceClause(q, 1, { kind: "clause", field: "fase", neg: true, values: ["Chiuso"] }),
    "tipo: impact -fase: Chiuso testo libero ordina per: aggiornata desc",
  );
  assert.equal(replaceClause(q, 0, null), "fase: Aperto testo libero ordina per: aggiornata desc");
  assert.equal(
    addClause("tipo: x ordina per: titolo", { kind: "clause", field: "creata", neg: false, values: ["mese"] }),
    "tipo: x creata: mese ordina per: titolo",
  );
});

test("query vuota o senza clausole", () => {
  assert.deepEqual(parseQuery(""), []);
  assert.deepEqual(clausesOf("solo testo"), []);
  assert.equal(formatQuery(parseQuery("solo testo")), "solo testo");
  assert.equal(setClause("", "tipo", ["risk"]), "tipo: risk");
});

test("una sottoquery resta intera quando si tocca un altro chip", () => {
  const q = "tipo: application collegata: (tipo: risk fase: aperta ordina per: titolo) ordina per: titolo asc";
  const c = clausesOf(q);
  assert.deepEqual(
    c.map((x) => x.field),
    ["tipo", "collegata"],
  );
  assert.deepEqual(c[1].values, ["(tipo: risk fase: aperta ordina per: titolo)"]);
  assert.equal(formatQuery(parseQuery(q)), q);
  assert.equal(
    replaceClause(q, 0, null),
    "collegata: (tipo: risk fase: aperta ordina per: titolo) ordina per: titolo asc",
  );
  assert.deepEqual(sortOf(q), { field: "titolo", dir: "asc" });
});

test("lo stesso campo due volte vale insieme: cambiare un altro filtro non lo trasforma in «una o l'altra»", () => {
  const q = withLabel(withLabel("tipo: story", "pagamenti"), "urgente");
  assert.equal(q, "tipo: story etichetta: pagamenti etichetta: urgente");
  assert.equal(clausesOf(q).length, 3);
  assert.equal(replaceClause(q, 0, null), "etichetta: pagamenti etichetta: urgente");
});

test("il clic su un'etichetta: nomi che si somigliano, con spazi o uguali a una parola del linguaggio", () => {
  assert.equal(withLabel("etichetta: ab", "a"), "etichetta: ab etichetta: a");
  assert.equal(withLabel("etichetta: ab", "AB"), "etichetta: ab");
  assert.equal(withLabel("", "da rifare"), 'etichetta: "da rifare"');
  assert.equal(withLabel("", "nessuno"), 'etichetta: "nessuno"');
  assert.equal(withLabel("ordina per: titolo asc", "a"), "etichetta: a ordina per: titolo asc");
});

test("l'intestazione sostituisce l'ordinamento scritto in qualunque modo", () => {
  for (const s of [
    "ordina per: fase",
    "order by: fase desc",
    "ordinamento per: fase crescente",
    "sort: fase",
    '"x" sort by: fase',
  ])
    assert.equal(
      withSort(s, "scadenza", "asc").match(/ordina per|order by|sort|ordinamento/g)?.length,
      1,
      withSort(s, "scadenza", "asc"),
    );
  assert.equal(withSort("tipo: risk", "data go", "desc"), 'tipo: risk ordina per: "data go" desc');
  assert.deepEqual(sortOf("order by: Stato decrescente"), { field: "stato", dir: "desc" });
  assert.deepEqual(sortOf("ordina per: fase"), { field: "fase", dir: undefined });
  assert.equal(sortOf("fase: Triage"), null);
});

test("la fase «Chiusa» e la parola chiusa sono due valori diversi", () => {
  assert.equal(sameValue('"Chiusa"', "chiusa"), false);
  assert.equal(sameValue('"Triage"', "triage"), true);
  assert.equal(sameValue("> 5", ">5"), true);
});

test("ciò che si scrive nel pannello di un filtro diventa un valore che il server accetta", () => {
  const number = (s: string) => typedValue("number", s, parseAmount);
  assert.equal(number("1.250,50"), "1250.5");
  assert.equal(number("> 5"), ">5");
  assert.equal(number(">=1,5"), ">=1.5");
  assert.equal(number("10 .. 50"), "10..50");
  assert.equal(number("..50"), "..50");
  assert.equal(number("vuoto"), "vuoto");
  assert.equal(number("abc"), null);
  assert.equal(number(".."), null);
  const duration = (s: string) => typedValue("duration", s, parseAmount);
  assert.equal(duration("2g 3h"), "2g3h");
  assert.equal(duration("> 1,5h"), ">1.5h");
  assert.equal(duration("2h..3g"), "2h..3g");
  assert.equal(duration("tanto"), null);
  const date = (s: string) => typedValue("date", s, parseAmount);
  assert.equal(date("31/12/2026"), "2026-12-31");
  assert.equal(date("> 1/2/2026"), ">2026-02-01");
  assert.equal(date("2026-01-01..2026-03-31"), "2026-01-01..2026-03-31");
  assert.equal(date("-7g"), "-7g");
  assert.equal(date("il mese scorso"), null);
  const text = (s: string) => typedValue("text", s, parseAmount);
  assert.equal(text("acme"), "*acme*");
  assert.equal(text("acme srl"), '"*acme srl*"');
  assert.equal(text("acme*"), "acme*");
  assert.equal(typedValue("name", "In produzione", parseAmount), '"In produzione"');
});

test("da un errore si esce togliendo solo il pezzo sbagliato", () => {
  const q = "tipo: business_request fase: Inesistente pagamenti ordina per: sponsor asc";
  assert.equal(withoutPartAt(q, q.indexOf("sponsor"))?.query, "tipo: business_request fase: Inesistente pagamenti");
  const f = withoutPartAt(q, q.indexOf("Inesistente"));
  assert.equal(f?.query, "tipo: business_request pagamenti ordina per: sponsor asc");
  assert.equal(f?.part.kind === "clause" && f.part.field, "fase");
  assert.equal(withoutPartAt(q, q.indexOf("pagamenti") + 2), null);
});
