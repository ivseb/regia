// Campagne con ricette e Renovate governato (src/vulnCampaign.ts): strade, stati dei bersagli,
// percentuale, scadenze, ordine degli aggiornamenti e controllo della politica. `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import {
  CHIUSI, STATI, aggiornamentiDi, applicazioniAggiornamenti, contaStati, daGuardare, giorniAllaScadenza, jsonLeggibile, ordinaAggiornamenti, ordinaBersagli,
  percentuale, pesoStrada, problemiPolitica, scadenzaPredefinita, stradaPeggiore,
} from "../src/vulnCampaign.ts";

const GIORNO = 86_400_000;

test("le strade vanno dalla più leggera alla più invasiva, come nel server", () => {
  assert.ok(pesoStrada("lockfile") < pesoStrada("direct"));
  assert.ok(pesoStrada("direct") < pesoStrada("parent"));
  assert.ok(pesoStrada("major") < pesoStrada("override"));
  assert.equal(pesoStrada(""), -1);
  assert.equal(pesoStrada(null), -1);
  assert.equal(pesoStrada("boh"), -1);
});

test("strada peggiore della ricetta: solo se più invasiva, e solo se entrambe note", () => {
  assert.equal(stradaPeggiore("direct", "override"), true);
  assert.equal(stradaPeggiore("parent", "lockfile"), false);
  assert.equal(stradaPeggiore("direct", "direct"), false);
  assert.equal(stradaPeggiore("", "override"), false);
  assert.equal(stradaPeggiore("direct", ""), false);
});

test("conteggio degli stati: tutti presenti, anche a zero; gli sconosciuti non contano", () => {
  const c = contaStati([{ state: "todo" }, { state: "todo" }, { state: "released" }, { state: "boh" }]);
  assert.equal(c.todo, 2);
  assert.equal(c.released, 1);
  assert.equal(c.late, 0);
  assert.deepEqual(Object.keys(c), [...STATI]);
  assert.deepEqual(CHIUSI, ["released", "not_affected", "exception"]);
});

test("percentuale per difetto, limitata fra 0 e 100", () => {
  assert.equal(percentuale(2, 3), 66);
  assert.equal(percentuale(2, 5), 40);
  assert.equal(percentuale(0, 0), 0);
  assert.equal(percentuale(5, 5), 100);
  assert.equal(percentuale(7, 5), 100);
  assert.equal(percentuale(Number.NaN, 5), 0);
});

test("bersagli: prima quelli in ritardo e da fare, poi per nome", () => {
  const xs = ordinaBersagli([
    { state: "released", service: "a" },
    { state: "todo", service: "z" },
    { state: "late", service: "m" },
    { state: "todo", service: "b" },
    { state: "boh", service: "c" },
  ]);
  assert.deepEqual(xs.map((x) => `${x.state}:${x.service}`), ["late:m", "todo:b", "todo:z", "released:a", "boh:c"]);
});

test("giorni alla scadenza: oggi è 0, ieri -1, senza data null", () => {
  const now = Date.parse("2026-12-04T10:00:00Z");
  assert.equal(giorniAllaScadenza("2026-12-04T20:00:00Z", now), 0);
  assert.equal(giorniAllaScadenza("2026-12-06T11:00:00Z", now), 2);
  assert.equal(giorniAllaScadenza("2026-12-04T09:00:00Z", now), -1);
  assert.equal(giorniAllaScadenza("2026-12-02T09:00:00Z", now), -3);
  assert.equal(giorniAllaScadenza(null, now), null);
  assert.equal(giorniAllaScadenza("non è una data", now), null);
});

test("scadenza predefinita: 48 ore sulle critiche, poi la più vicina se futura, poi due settimane", () => {
  const now = Date.parse("2026-12-04T10:00:00Z");
  assert.equal(scadenzaPredefinita("critical", "2026-12-20T00:00:00Z", now).getTime(), now + 2 * GIORNO);
  assert.equal(scadenzaPredefinita("high", "2026-12-20T00:00:00Z", now).toISOString(), "2026-12-20T00:00:00.000Z");
  assert.equal(scadenzaPredefinita("high", "2026-12-01T00:00:00Z", now).getTime(), now + 14 * GIORNO);
  assert.equal(scadenzaPredefinita("medium", null, now).getTime(), now + 14 * GIORNO);
});

test("aggiornamenti: prima quelli bloccati, poi gli override, poi i più vecchi", () => {
  const xs = ordinaAggiornamenti([
    { ref: "1", risk: "ok", opened_at: "2026-11-01T00:00:00Z" },
    { ref: "2", risk: "override", opened_at: "2026-12-01T00:00:00Z" },
    { ref: "3", risk: "locked", opened_at: "2026-12-02T00:00:00Z" },
    { ref: "4", risk: "ok", opened_at: "2026-10-01T00:00:00Z" },
  ]);
  assert.deepEqual(xs.map((x) => x.ref), ["3", "2", "4", "1"]);
  assert.equal(daGuardare(xs), 2);
});

test("aggiornamenti: le applicazioni per nome, quelle senza applicazione in fondo, e il filtro", () => {
  const xs = [
    { ref: "1", application_key: "APP-2", application: "Ordini", risk: "ok" },
    { ref: "2", application_key: null, application: null, risk: "locked" },
    { ref: "3", application_key: "APP-1", application: "Magazzino", risk: "override" },
    { ref: "4", application_key: "APP-2", application: "Ordini", risk: "locked" },
  ];
  assert.deepEqual(applicazioniAggiornamenti(xs), [
    { key: "APP-1", name: "Magazzino", count: 1, risky: 1 },
    { key: "APP-2", name: "Ordini", count: 2, risky: 1 },
    { key: "", name: "", count: 1, risky: 1 },
  ]);
  assert.deepEqual(aggiornamentiDi(xs, "").map((x) => x.ref), ["1", "2", "3", "4"]);
  assert.deepEqual(aggiornamentiDi(xs, "APP-2").map((x) => x.ref), ["1", "4"]);
  assert.deepEqual(aggiornamentiDi(xs, "-").map((x) => x.ref), ["2"]);
});

test("politica di Renovate: criticità mancanti, giorni fuori scala, unione da sé sulle critiche", () => {
  const crits = ["low", "medium", "high", "critical"];
  const ok = {
    low: { min_release_age_days: 3, automerge: "patch" },
    medium: { min_release_age_days: 7, automerge: "patch" },
    high: { min_release_age_days: 14, automerge: "none" },
    critical: { min_release_age_days: 14, automerge: "none" },
  };
  assert.deepEqual(problemiPolitica(ok, crits, 90), []);
  assert.deepEqual(problemiPolitica({ ...ok, critical: undefined as never }, crits, 90), ["renovate_classes"]);
  assert.deepEqual(problemiPolitica({ ...ok, low: { min_release_age_days: 120, automerge: "patch" } }, crits, 90), ["renovate_days"]);
  assert.deepEqual(problemiPolitica({ ...ok, medium: { min_release_age_days: 1.5, automerge: "patch" } }, crits, 90), ["renovate_days"]);
  assert.deepEqual(problemiPolitica({ ...ok, critical: { min_release_age_days: 14, automerge: "patch" } }, crits, 90), ["renovate_automerge_critical"]);
  assert.deepEqual(problemiPolitica(null, crits, 90), ["renovate_classes"]);
});

test("JSON leggibile: rientra il JSON, lascia il resto com'è", () => {
  assert.equal(jsonLeggibile('{"a":1}'), '{\n  "a": 1\n}');
  assert.equal(jsonLeggibile("non json"), "non json");
  assert.equal(jsonLeggibile(""), "");
  assert.equal(jsonLeggibile(null), "");
});
