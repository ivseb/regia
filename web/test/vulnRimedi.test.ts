// Il flusso di correzione (src/vulnRimedi.ts): l'avviso di una CVE, i rimedi, il percorso
// delle dipendenze e la scheda d'impatto. `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import { avvisoDellaCVE, perApplicazione, riepilogoRimedi } from "../src/vulnRimedi.ts";

const r = (kind: "image" | "library" | "no_fix", findings: number, service: string, application?: string | null) =>
  ({ kind, findings, service, application_key: application ? application.toLowerCase() : null, application: application ?? null });

test("rimedi: il riepilogo conta gli interventi e le vulnerabilità che chiudono, a parte quelle da decidere", () => {
  assert.deepEqual(riepilogoRimedi(null), { interventi: 0, chiuse: 0, daDecidere: 0, vulnDaDecidere: 0 });
  const items = [r("library", 3, "orders", "Ordini"), r("image", 5, "orders", "Ordini"), r("no_fix", 2, "orders", "Ordini"), r("no_fix", 1, "web")];
  assert.deepEqual(riepilogoRimedi(items), { interventi: 2, chiuse: 8, daDecidere: 2, vulnDaDecidere: 3 });
});

test("rimedi: raggruppati per applicazione, o per servizio se non ce n'è una, nell'ordine dato", () => {
  const items = [r("library", 1, "orders", "Ordini"), r("library", 1, "web"), r("image", 2, "orders-batch", "Ordini"), r("no_fix", 1, "web")];
  const g = perApplicazione(items);
  assert.deepEqual(g.map((x) => [x.nome, x.items.length]), [["Ordini", 2], ["web", 2]]);
  assert.deepEqual(perApplicazione(undefined), []);
});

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
