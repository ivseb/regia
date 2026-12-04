// Il flusso di correzione (src/vulnRimedi.ts): l'avviso di una CVE, i rimedi, il percorso
// delle dipendenze e la scheda d'impatto. `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import { avvisoDellaCVE } from "../src/vulnRimedi.ts";

test("avviso: la prima descrizione che c'è e gli indirizzi distinti, solo http(s)", () => {
  assert.deepEqual(avvisoDellaCVE(null), { description: "", urls: [] });
  assert.deepEqual(avvisoDellaCVE([{}, { description: "  ", url: "" }]), { description: "", urls: [] });
  const a = avvisoDellaCVE([
    { description: null, url: "https://avviso.example/1" },
    { description: " Overflow nel parser ", url: "https://avviso.example/1" },
    { description: "Un'altra", url: "javascript:alert(1)" },
    { url: "http://avviso.example/2" },
    { url: "https://avviso.example/3" },
    { url: "https://avviso.example/4" },
  ]);
  assert.equal(a.description, "Overflow nel parser");
  assert.deepEqual(a.urls, ["https://avviso.example/1", "http://avviso.example/2", "https://avviso.example/3"]);
  assert.deepEqual(avvisoDellaCVE([{ url: "https://a.example/x" }, { url: "https://a.example/y" }], 1).urls, ["https://a.example/x"]);
});
