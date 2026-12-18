import { test } from "node:test";
import assert from "node:assert/strict";
import { initLanguage, loadApplicationLanguage, lookup, setLang, withTexts } from "../src/i18n/core.ts";
import { loaders } from "../src/i18n/loaders.gen.ts";
import it from "../src/i18n/it/index.ts";
import en from "../src/i18n/en/index.ts";

test("i pacchetti ricostruiscono esattamente il catalogo originale", async () => {
  for (const lang of ["it", "en"] as const) {
    const packs = await Promise.all(Object.values(loaders[lang]).map(async (load) => (await load()).default));
    const all = lang === "it" ? it : en;
    assert.equal(
      packs.reduce((n, p) => n + Object.keys(p).length, 0),
      Object.keys(all).length,
    );
    assert.deepEqual(Object.assign({}, ...packs), all);
  }
});

test("il login non dipende dai testi delle route e il cambio lingua conserva le aree attive", async () => {
  await initLanguage();
  await setLang("it", false);
  assert.equal(lookup("auth.login.title"), it["auth.login.title"]);
  assert.equal(lookup("altro.gitea.path"), undefined);
  await loadApplicationLanguage("en");
  assert.equal(lookup("altro.gitea.path"), undefined);
  await withTexts("integrations", Promise.resolve());
  assert.equal(lookup("altro.gitea.path"), en["altro.gitea.path"]);
  await setLang("it", false);
  assert.equal(lookup("altro.gitea.path"), it["altro.gitea.path"]);
});
