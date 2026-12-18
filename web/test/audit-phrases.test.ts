// Registro di audit in parole: oggetto con tipo, chiave e nome; dettagli in righe (`pnpm test`).
import { test } from "node:test";
import assert from "node:assert/strict";
import { setLang } from "../src/i18n/core.ts";

await setLang("it", false);
import { detailLines, entityText } from "../src/configHub/auditPhrases.ts";

const ID = "01a238e8-1111-2222-3333-444455556666";
const ANNA = "0b000000-1111-2222-3333-444455556666";

test("l'oggetto della voce ha tipo, chiave e nome al posto dell'identificativo", () => {
  assert.equal(
    entityText("approval_step", ID, { [ID]: { key: "WEB-12", name: "Rinnovo del portale" } }),
    "Passo di approvazione · WEB-12 · Rinnovo del portale",
  );
  assert.equal(entityText("approval_step", ID, {}), `Passo di approvazione ${ID}`);
});

test("i dettagli diventano righe con i nomi delle persone", () => {
  const l = detailLines(
    { reason: "Cambio di team", member_id: ANNA, replace: true, items: [ANNA] },
    { [ANNA]: { name: "Anna Rossi" } },
  );
  assert.deepEqual(l, [
    { label: "Motivazione", value: "Cambio di team" },
    { label: "Persona", value: "Anna Rossi" },
    { label: "Sostituisce chi c'era", value: "sì" },
    { label: "Elementi", value: "Anna Rossi" },
  ]);
});
