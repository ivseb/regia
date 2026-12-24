// Collegamenti delle pipeline: quale gruppo si apre, che cosa è arrivato, e righe che restano sicure da incollare.
import { test } from "node:test";
import assert from "node:assert/strict";
import it from "../src/i18n/it/connections.ts";
import en from "../src/i18n/en/connections.ts";
import { opened, progress, reasons, refused, serviceNameFrom, validateLinks } from "../src/lib/connections.ts";
import {
  deployCommand,
  analyzePiece,
  deployPiece,
  piece,
  plainAddress,
  plainName,
  SYSTEMS,
  writtenService,
} from "../src/lib/pipelinePieces.ts";
import type { ApplicationHealth, Connection, ConnectionState } from "../src/api/connectionsApi.ts";

const app = (state: ConnectionState) => ({ state }) as ApplicationHealth;

test("si apre il primo gruppo che ha bisogno di qualcuno, o quello chiesto", () => {
  assert.equal(opened([app("all"), app("never"), app("part")]), "part");
  assert.equal(opened([app("all"), app("supplier")]), "all");
  assert.equal(opened([app("stopped")], "all"), "all");
  assert.deepEqual(validateLinks({ state: "supplier", app: "x", mine: "1" }), {
    app: "x",
    connect: undefined,
    state: undefined,
    mine: true,
  });
});

const connection = (service: object, used: string | null): Connection =>
  ({
    now: "2026-12-23T10:01:00Z",
    keys: [{ id: "k", created_at: "2026-12-23T10:00:00+01:00", last_used_at: used }],
    application: { services: [{ name: "Negozio-api", located: false, ...service }] },
  }) as unknown as Connection;

test("conta ciò che arriva dopo la chiave, senza confonderlo con quello di prima", () => {
  const c = connection({ scan_at: "2026-12-23T09:30:00Z", deploy_at: "2026-12-20T09:00:00Z" }, "2026-12-23T09:30:00Z");
  const p = progress(c, "negozio-API");
  assert.deepEqual([p.scans, p.deploys, p.where], ["arrived", "before", "waiting"]);
  assert.equal(refused(c, p), false);
  const located = connection({ deploy_at: "2026-12-23T09:30:00Z", located: true }, null);
  assert.equal(progress(located, "negozio-api").where, "arrived");
  assert.equal(progress(located, "altro").deploys, "waiting");
});

test("un invio rifiutato si dice solo dopo qualche secondo", () => {
  const late = connection({}, "2026-12-23T10:00:30Z");
  assert.equal(refused(late, progress(late, "negozio-api")), true);
  const now = connection({}, "2026-12-23T10:00:55Z");
  assert.equal(refused(now, progress(now, "negozio-api")), false);
  const idle = connection({}, null);
  assert.equal(refused(idle, progress(idle, "negozio-api")), false);
});

test("i nomi e gli indirizzi non portano comandi nella pipeline", () => {
  assert.equal(serviceNameFrom("Città & Sinistri (web)"), "citta-sinistri-web");
  assert.equal(plainName("  nuvola; rm -rf / $(x) "), "nuvola-rm--rf-/-x");
  assert.equal(plainName("--status"), "status");
  assert.equal(plainAddress("https://portale.azienda.it:8443/area"), "https://portale.azienda.it:8443/area");
  assert.equal(plainAddress("https://a.it/$(x)"), "");
  assert.equal(plainAddress("https://a.it/?q=1&b=2"), "");
  const bad = { environment: "prod", platform: "a`b`", exposure: "internal", address: "https://a.it/;ls" };
  assert.equal(deployCommand(bad), "deploy --environment prod --status succeeded --platform ab --exposure internal");
});

test("ogni sistema ha le due parti, con il segreto citato e mai scritto", () => {
  const w = { environment: "prod", platform: "openshift-prod", exposure: "internal", address: "https://a.it" };
  for (const { k } of SYSTEMS) {
    const scan = piece(k, "https://regia.test", "negozio-api");
    const deploy = deployPiece(k, "https://regia.test", "negozio-api", w);
    assert.match(scan, k === "curl" ? /vuln-reports/ : /scan/, k);
    assert.match(deploy, /openshift-prod/, k);
    assert.match(deploy, /https:\/\/a\.it/, k);
    assert.doesNotMatch(scan + deploy, /myk_|myt_/, k);
    const analyze = analyzePiece(k, "https://regia.test", "negozio-api");
    if (k === "curl") assert.equal(analyze, "");
    else {
      assert.match(analyze, k === "gitlab" ? /extends: \.regia-analyze/ : /analyze --dir \./, k);
      // L'immagine piccola non ha gli strumenti per il codice, e due passi con lo stesso nome si coprono.
      assert.doesNotMatch(analyze, /regia-ci:latest|scan --dir|analisi:|\.regia-scan/, k);
    }
  }
  // Il modello di Azure chiama il parametro «nome»: un altro nome fa fallire la pipeline.
  assert.match(piece("azure", "https://regia.test", "x"), /^ {6}nome: Regia/m);
  assert.equal(writtenService("altro", "Negozio Web"), "'Negozio Web'");
  assert.equal(writtenService("altro", "negozio-web"), "negozio-web");
});

test("lo stesso motivo si dice una volta sola, con i suoi servizi", () => {
  const w = (service: string, code: "never" | "stopped", since: string | null) => ({ service, code, since, every: 0 });
  const got = reasons([w("a", "never", null), w("b", "stopped", "2026-12-01T10:00:00Z"), w("c", "never", null)]);
  assert.deepEqual(
    got.map((r) => [r.why.code, r.services]),
    [
      ["never", ["a", "c"]],
      ["stopped", ["b"]],
    ],
  );
});

test("i motivi si possono leggere insieme senza contraddirsi", () => {
  // Un servizio può non mandare né vulnerabilità né rilasci: il primo motivo non può dire che i rilasci arrivano.
  for (const texts of [it, en]) {
    assert.doesNotMatch(texts["connections.w.scans_never"], /rilasci|releases/i);
    assert.match(texts["connections.w.deploys_never"], /rilascia|released/i);
  }
});
