// Il flusso di correzione (src/pages/vulnerabilities/vulnRemedies.ts): l'avviso di una CVE, le righe accorpate e
// l'ambito dei pacchetti. `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import { mergeSameCVE, elsewhereGrouped, packageScope, cveNotice } from "../src/pages/vulnerabilities/vulnRemedies.ts";

test("avviso: la prima descrizione che c'è e gli indirizzi distinti, solo http(s)", () => {
  assert.deepEqual(cveNotice(null), { description: "", urls: [] });
  assert.deepEqual(cveNotice([{}, { description: "  ", url: "" }]), { description: "", urls: [] });
  const a = cveNotice([
    { description: null, url: "https://avviso.example/1" },
    { description: " Overflow nel parser ", url: "https://avviso.example/1" },
    { description: "Un'altra", url: "javascript:alert(1)" },
    { url: "http://avviso.example/2" },
    { url: "https://avviso.example/3" },
    { url: "https://avviso.example/4" },
  ]);
  assert.equal(a.description, "Overflow nel parser");
  assert.deepEqual(a.urls, ["https://avviso.example/1", "http://avviso.example/2", "https://avviso.example/3"]);
  assert.deepEqual(cveNotice([{ url: "https://a.example/x" }, { url: "https://a.example/y" }], 1).urls, [
    "https://a.example/x",
  ]);
});

test("stessa CVE su più pacchetti dello stesso servizio: una riga sola con gli altri sotto", () => {
  const v = (id: string, cve: string, service_id: string | null, pkg: string, stage = "open") => ({
    id,
    cve,
    service_id,
    stage,
    package: pkg,
  });
  const righe = mergeSameCVE([
    v("1", "CVE-1", "s1", "busybox"),
    v("2", "CVE-2", "s1", "openssl"),
    v("3", "CVE-1", "s1", "busybox-binsh"),
    v("4", "CVE-1", "s2", "busybox"),
    v("5", "CVE-1", "s1", "ssl_client"),
    v("6", "CVE-1", "s1", "ssl_client", "resolved"),
    v("7", "CVE-1", null, "a"),
    v("8", "CVE-1", null, "b"),
  ]);
  assert.deepEqual(
    righe.map((r) => [r.principale.id, r.altri.map((a) => a.id)]),
    [
      ["1", ["3", "5"]],
      ["2", []],
      ["4", []],
      ["6", []],
      ["7", []],
      ["8", []],
    ],
  );
  assert.deepEqual(mergeSameCVE(null), []);
});

test("la stessa vulnerabilità altrove: una riga per applicazione, pacchetti senza doppioni", () => {
  const o = (application: string | null, service: string | null, pkg: string | null) => ({
    application,
    service,
    package: pkg,
  });
  assert.deepEqual(
    elsewhereGrouped([
      o("Ordini", "orders", "busybox"),
      o("Ordini", "orders", "ssl_client"),
      o("Ordini", "batch", "busybox"),
      o(null, "web", "busybox"),
      o(null, null, null),
    ]),
    [
      { nome: "Ordini", packages: ["busybox", "ssl_client"] },
      { nome: "web", packages: ["busybox"] },
      { nome: "—", packages: [] },
    ],
  );
});

test("ambito dello SBOM: si dice solo ciò che lo SBOM dichiara", () => {
  assert.equal(packageScope("development"), "development");
  assert.equal(packageScope("excluded"), "excluded");
  assert.equal(packageScope("optional"), "optional");
  // «required» o niente: nessuna frase, e mai una deduzione («solo nei test»).
  assert.equal(packageScope("required"), null);
  assert.equal(packageScope(""), null);
  assert.equal(packageScope(null), null);
  assert.equal(packageScope("test"), null);
});

test("i problemi nel codice non si uniscono, e nemmeno la stessa CVE in due immagini di base", () => {
  const row = (id: string, more: object) => ({
    id,
    cve: "generic-key",
    service_id: "s1",
    stage: "open",
    package: "generic-key",
    ...more,
  });
  const secrets = [row("1", { category: "secret" }), row("2", { category: "secret" })];
  assert.equal(mergeSameCVE(secrets).length, 2);
  const images = ["node:24", "alpine:3.24"].map((base_image, i) =>
    row(String(i), { cve: "CVE-2026-1", category: "vulnerability", base_image }),
  );
  assert.equal(mergeSameCVE(images).length, 2);
});
