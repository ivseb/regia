// La storia di un progetto dice che cosa è successo ai requisiti in blocco, e non che ne è nato uno.
import test from "node:test";
import assert from "node:assert/strict";
import { requirementLine } from "../src/pages/elements/requirementHistory.ts";
import { setLang, tr, type Key } from "../src/i18n/core.ts";

test("le azioni in blocco sui requisiti hanno la loro frase", async () => {
  await setLang("it");
  const line = (field: string, done?: number) =>
    requirementLine({
      h: (k, p) => tr(`work.elementsections.h.${k}` as Key, p),
      field,
      added: done === undefined ? null : { done, skipped: 0 },
    });
  assert.equal(line("bulk_accept", 3), "ha accettato 3 requisiti insieme");
  assert.equal(line("bulk_ready", 1), "ha segnato come realizzato 1 requisito");
  assert.equal(line("bulk_verify", 4), "ha registrato 4 verifiche superate insieme");
  assert.equal(line("created"), "ha creato il requisito");
});
