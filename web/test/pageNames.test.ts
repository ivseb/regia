// I messaggi che mandano a una pagina la chiamano col nome che ha nel menu: «Governance» e «Approvazioni» sono aree o
// elenchi diversi da quello in cui si crea un organo o si sceglie chi approva.
import { test } from "node:test";
import assert from "node:assert/strict";
import itAll from "../src/i18n/it/index.ts";
import enAll from "../src/i18n/en/index.ts";

const KEYS = [
  "errors.validation.approval.body_not_configured",
  "errors.validation.projects.gate_no_policy",
  "errors.validation.projects.cr_no_policy",
  "work.cabina.pack.plan",
];

const pages = {
  it: [itAll["portfolio.tab.committees"], itAll["configHub.indice.e.chiApprova.t"]],
  en: [enAll["portfolio.tab.committees"], enAll["configHub.indice.e.chiApprova.t"]],
};

test("i messaggi chiamano le pagine col loro nome", () => {
  for (const [lang, all] of [
    ["it", itAll],
    ["en", enAll],
  ] as const)
    for (const k of KEYS) {
      const text = String((all as Record<string, unknown>)[k]);
      assert.ok(
        pages[lang].some((name) => text.includes(String(name))),
        `${lang} ${k}: «${text}» non nomina ${pages[lang].join(" o ")}`,
      );
    }
});
