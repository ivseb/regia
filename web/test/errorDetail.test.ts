// Messaggi d'errore del server: senza il nome tecnico del campo davanti (web/src/lib/errorDetail.ts).
// `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import { withoutField } from "../src/lib/errorDetail.ts";

test("il prefisso «<field>: » si toglie", () => {
  assert.equal(withoutField("state: la fase non è raggiungibile", "state"), "la fase non è raggiungibile");
  assert.equal(
    withoutField("week: la settimana non è in attesa di approvazione", "week"),
    "la settimana non è in attesa di approvazione",
  );
  assert.equal(
    withoutField("approval: nessuna politica di approvazione", "approval"),
    "nessuna politica di approvazione",
  );
});

test("senza campo, o con un campo diverso, il dettaglio resta com'è", () => {
  assert.equal(withoutField("state: la fase non è raggiungibile"), "state: la fase non è raggiungibile");
  assert.equal(withoutField("state: la fase non è raggiungibile", ""), "state: la fase non è raggiungibile");
  assert.equal(withoutField("Accettata: il valore è nel campo", "approval"), "Accettata: il valore è nel campo");
  assert.equal(withoutField("la data stateale: x", "state"), "la data stateale: x");
});

test("un dettaglio fatto del solo prefisso non diventa vuoto", () => {
  assert.equal(withoutField("state: ", "state"), "state: ");
});
