import assert from "node:assert/strict";
import test from "node:test";
import { defaultParseSearch } from "@tanstack/react-router";
import { listSearchString, validateListSearch } from "../src/routeSearch.ts";

const reopen = (q: string) => validateListSearch(defaultParseSearch(listSearchString({ q }))).q;

test("il link copiato riapre la stessa query, anche quando somiglia a un numero o a un testo tra virgolette", () => {
  for (const q of [
    "tipo: risk ordina per: titolo asc",
    "2024",
    "007",
    "true",
    '"data go"',
    'etichetta: "a & b" +x',
    "1.50",
    "",
  ])
    assert.equal(reopen(q), q);
});

test("un numero scritto a mano nell'indirizzo è una ricerca", () => {
  assert.equal(validateListSearch(defaultParseSearch("?q=2024")).q, "2024");
  assert.equal(validateListSearch(defaultParseSearch("?sel=RQ-1")).q, undefined);
});
