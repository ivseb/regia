// Il foglio di calcolo di «Da completare» (src/lib/reachSheet.ts): andata e ritorno, ed elenchi nati altrove.
import { test } from "node:test";
import assert from "node:assert/strict";
import { decodeCsv, isWorkbook } from "../src/lib/csv.ts";
import { readSheet, sheetText, type Labels } from "../src/lib/reachSheet.ts";

const labels: Labels = {
  columns: {
    application: "Applicazione",
    service: "Servizio",
    environment: "Ambiente",
    address: "Indirizzo",
    exposure: "Chi la raggiunge",
    platform: "Dove gira",
    id: "Codice Regia",
  },
  exposures: {
    internet: "Chiunque, da Internet",
    restricted: "Da Internet, solo con VPN o accesso",
    internal: "Solo dalla rete interna",
    isolated: "Nessuno da fuori",
  },
};
const row = {
  row: 2,
  id: "a-1",
  application: "Sinistri; auto",
  service: "=web",
  environment: "prod",
  address: "https://sinistri.example.test",
  exposure: "restricted",
  platform: "",
};

test("a downloaded sheet reads back as it was", () => {
  assert.deepEqual(readSheet(sheetText([row], labels), labels), [row]);
});

test("a list made elsewhere is understood by its column names", () => {
  const got = readSheet("Env,Hosting,App,Exposure\nprod,AWS,Polizze,Interna\nprod,,Rete,boh\n", labels);
  assert.deepEqual(
    got?.map((x) => [x.row, x.application, x.environment, x.platform, x.exposure]),
    [
      [2, "Polizze", "prod", "AWS", "internal"],
      [3, "Rete", "prod", "", "boh"],
    ],
  );
});

test("without a way to recognise the application the file is refused", () => {
  assert.equal(readSheet("Applicazione,Note\nPolizze,x\n", labels), null);
  assert.equal(readSheet("", labels), null);
});

test("Windows characters and Excel workbooks are recognised", () => {
  assert.equal(decodeCsv(new Uint8Array([0x63, 0x69, 0x74, 0x74, 0xe0]).buffer), "città");
  assert.equal(decodeCsv(new TextEncoder().encode("città").buffer as ArrayBuffer), "città");
  assert.equal(isWorkbook(new Uint8Array([0x50, 0x4b, 3, 4]).buffer), true);
});
