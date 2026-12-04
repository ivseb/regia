// Il flusso di correzione (src/vulnRimedi.ts): l'avviso di una CVE, i rimedi, il percorso
// delle dipendenze e la scheda d'impatto. `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import { accorpaStessaCVE, altriServiziConPacchetto, altroveRaggruppato, ambitoDelPacchetto, avvisoDellaCVE, perApplicazione, restanoSenzaCorrezione, riepilogoRimedi } from "../src/vulnRimedi.ts";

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

test("stessa CVE su più pacchetti dello stesso servizio: una riga sola con gli altri sotto", () => {
  const v = (id: string, cve: string, service_id: string | null, pkg: string, stage = "open") => ({ id, cve, service_id, stage, package: pkg });
  const righe = accorpaStessaCVE([
    v("1", "CVE-1", "s1", "busybox"),
    v("2", "CVE-2", "s1", "openssl"),
    v("3", "CVE-1", "s1", "busybox-binsh"),
    v("4", "CVE-1", "s2", "busybox"),
    v("5", "CVE-1", "s1", "ssl_client"),
    v("6", "CVE-1", "s1", "ssl_client", "resolved"),
    v("7", "CVE-1", null, "a"),
    v("8", "CVE-1", null, "b"),
  ]);
  assert.deepEqual(righe.map((r) => [r.principale.id, r.altri.map((a) => a.id)]), [
    ["1", ["3", "5"]], ["2", []], ["4", []], ["6", []], ["7", []], ["8", []],
  ]);
  assert.deepEqual(accorpaStessaCVE(null), []);
});

test("la stessa vulnerabilità altrove: una riga per applicazione, pacchetti senza doppioni", () => {
  const o = (application: string | null, service: string | null, pkg: string | null) => ({ application, service, package: pkg });
  assert.deepEqual(altroveRaggruppato([o("Ordini", "orders", "busybox"), o("Ordini", "orders", "ssl_client"), o("Ordini", "batch", "busybox"), o(null, "web", "busybox"), o(null, null, null)]), [
    { nome: "Ordini", packages: ["busybox", "ssl_client"] },
    { nome: "web", packages: ["busybox"] },
    { nome: "—", packages: [] },
  ]);
});

const pk = (id: string, kind: "image" | "library" | "no_fix", pkg: string, current: string, service_id: string, findings = 1) =>
  ({ id, kind, package: pkg, current, service: service_id.toUpperCase(), service_id, findings });

test("scheda d'impatto: gli altri servizi con lo stesso pacchetto e le vulnerabilità che restano senza correzione", () => {
  const items = [
    pk("1", "library", "go-jose", "4.1.4", "s1"),
    pk("2", "library", "go-jose", "4.1.2", "s2"),
    pk("3", "library", "go-jose", "4.1.4", "s1"),
    pk("4", "no_fix", "go-jose", "4.1.4", "s1", 2),
    pk("5", "no_fix", "go-jose", "4.0.0", "s1"),
    pk("6", "library", "lodash", "4.17.20", "s3"),
    pk("7", "image", "go-jose", "", "s4"),
  ];
  assert.deepEqual(altriServiziConPacchetto(items, items[0]), ["S2"]);
  assert.deepEqual(altriServiziConPacchetto(null, items[0]), []);
  assert.equal(restanoSenzaCorrezione(items, items[0]), 2);
  assert.equal(restanoSenzaCorrezione(items, items[5]), 0);
});

test("ambito dello SBOM: si dice solo ciò che lo SBOM dichiara", () => {
  assert.equal(ambitoDelPacchetto("development"), "development");
  assert.equal(ambitoDelPacchetto("excluded"), "excluded");
  assert.equal(ambitoDelPacchetto("optional"), "optional");
  // «required» o niente: nessuna frase, e mai una deduzione («solo nei test»).
  assert.equal(ambitoDelPacchetto("required"), null);
  assert.equal(ambitoDelPacchetto(""), null);
  assert.equal(ambitoDelPacchetto(null), null);
  assert.equal(ambitoDelPacchetto("test"), null);
});
