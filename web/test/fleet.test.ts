// Le regole di lettura di mappa ed elenco (src/lib/fleet.ts): filtri per ambiente, gruppi, che cosa si vede subito.
import { test } from "node:test";
import assert from "node:assert/strict";
import type { FleetApp, Place } from "../src/api/fleetApi.ts";
import {
  byAsset,
  byFix,
  byWhen,
  daysTo,
  firstFix,
  levelCount,
  levelOf,
  onlyOutside,
  picked,
  pressing,
  split,
  UNRELEASED,
  validateFleet,
  within,
} from "../src/lib/fleet.ts";

const place = (name: string, grave: number, x: Partial<Place> = {}): Place => ({
  name,
  production: name === "prod",
  state: grave ? "grave" : "fine",
  grave,
  versions: ["1"],
  services: 1,
  unchecked: 0,
  ...x,
});
const fix = (pkg: string, where: string[], x = {}) => ({
  package: pkg,
  to: "2",
  text: "",
  closes: 1,
  kev: false,
  where,
  loose: false,
  ...x,
});
const app = (id: string, x: Partial<FleetApp> = {}) =>
  ({
    application: { id, key: id, title: id, area_id: "a1", area: "Vendite", team: "", lead: "", supplier: "" },
    zone: "internal",
    when: "fine",
    priority: "",
    assets: [],
    places: [],
    fixes: [],
    grave: 0,
    due_at: null,
    criticality: "",
    ...x,
  }) as unknown as FleetApp;
const ids = (l: FleetApp[]) => l.map((a) => a.application.id);

const late = app("tardi", {
  when: "late",
  priority: "now",
  grave: 1,
  due_at: "2026-11-01",
  places: [place("prod", 1), place("collaudo", 0)],
  fixes: [fix("openssl", ["prod"])],
});
const outside = app("fuori", {
  when: "later",
  priority: "planned",
  grave: 1,
  places: [place("prod", 0), place("collaudo", 1)],
  fixes: [fix("openssl", ["collaudo"])],
});
const never = app("ignota", { when: "never" });
const fine = app("sana", { places: [place("prod", 0)] });
const fresh = app("nuova", {
  development: true,
  when: "before",
  priority: "planned",
  grave: 1,
  fixes: [fix("log4j", [])],
});
const all = [late, outside, never, fine, fresh];

test("lo stato: mai controllata non è a posto", () => {
  assert.deepEqual(all.map(levelOf), ["now", "soon", "never", "fine", "soon"]);
});

test("il filtro per ambiente guarda solo ciò che gira lì", () => {
  const staging = within(all, { env: "collaudo" });
  assert.deepEqual(ids(staging), ["tardi", "fuori"]);
  assert.deepEqual(staging.map(levelOf), ["fine", "soon"]);
  assert.deepEqual(ids(within(all, { env: UNRELEASED })), ["nuova"]);
  const unchecked = app("x", { places: [place("prod", 0, { state: "unchecked", unchecked: 1 })] });
  assert.equal(levelOf(within([unchecked], { env: "prod" })[0]), "never");
});

test("si cerca anche per libreria e per asset, senza badare agli accenti", () => {
  assert.deepEqual(ids(within(all, { q: "OpenSSL" })), ["tardi", "fuori"]);
  const a = app("polizza", { assets: [{ id: "1", key: "AST-1", title: "Attività" }] });
  assert.deepEqual(ids(within([a, fine], { q: "attivita" })), ["polizza"]);
});

test("per quando: prima i ritardi, quelle a posto si aprono a richiesta", () => {
  assert.deepEqual(
    byWhen(all).map((g) => [g.id, g.items.length, !!g.calm]),
    [
      ["late", 1, false],
      ["later", 1, false],
      ["before", 1, false],
      ["never", 1, false],
      ["fine", 1, true],
    ],
  );
});

test("per correzione: prima quella che serve subito, poi ciò che non ha un pacchetto, poi il resto", () => {
  const code = app("codice", {
    grave: 1,
    when: "later",
    priority: "planned",
    fixes: [fix("", ["prod"], { text: "x" })],
  });
  assert.deepEqual(
    byFix([...all, code]).map((g) => [g.id, ids(g.items)]),
    [
      ["fix:openssl", ["tardi", "fuori"]],
      ["fix:log4j", ["nuova"]],
      ["fix:", ["codice"]],
      ["never", ["ignota"]],
      ["fine", ["sana"]],
    ],
  );
});

test("un'applicazione in due asset si vede in tutti e due, chi non ne ha sta in fondo", () => {
  const two = app("due", {
    assets: [
      { id: "1", key: "", title: "Sinistri" },
      { id: "2", key: "", title: "Polizze" },
    ],
  });
  assert.deepEqual(
    byAsset([fine, two]).map((g) => [g.name, ids(g.items)]),
    [
      ["Polizze", ["due"]],
      ["Sinistri", ["due"]],
      ["", ["sana"]],
    ],
  );
});

test("che cosa si vede subito dipende da che cosa si guarda", () => {
  assert.deepEqual(ids(split(all, "urgency").calm), ["sana"]);
  const critical = app("vitale", { criticality: "critical" });
  const { loud, calm } = split([late, critical], "importance");
  assert.deepEqual([ids(loud), ids(calm)], [["vitale"], ["tardi"]]);
});

test("solo fuori dalla produzione, e la prima correzione da fare", () => {
  assert.deepEqual(onlyOutside(outside), ["collaudo"]);
  assert.deepEqual(onlyOutside(late), []);
  assert.deepEqual(onlyOutside(fresh), []);
  const f = firstFix({ fixes: [fix("a", [], { closes: 9 }), fix("b", [], { kev: true })] });
  assert.equal(f?.package, "b");
});

test("indirizzo: valori sconosciuti ignorati, filtri combinati", () => {
  assert.deepEqual(
    JSON.parse(JSON.stringify(validateFleet({ zone: "luna", level: "now", group: "fix", lens: "urgency", q: "x" }))),
    { q: "x", level: "now", group: "fix" },
  );
  assert.deepEqual(ids(picked(all, { level: "soon", zone: "internal" })), ["fuori", "nuova"]);
  // Il numero sul pulsante è quello che si trova premendolo, zona compresa.
  assert.equal(levelCount(all, { zone: "internal" }, "soon"), 2);
  assert.ok(levelCount(all, {}, "soon") >= 2);
});

test("il titolo parla di ciò che è urgente, altrimenti di ciò che ha una data: mai «niente» se qualcosa c'è", () => {
  const soon = app("soon", { when: "week", priority: "soon" as FleetApp["priority"] });
  const now = app("now", { when: "late", priority: "now" });
  assert.equal(pressing([app("fine"), soon, now]).level, "now");
  assert.deepEqual(
    pressing([app("fine"), soon]).apps.map((a) => a.application.id),
    ["soon"],
  );
  assert.equal(pressing([app("fine"), app("never", { when: "never" })]).level, "");
});

test("i giorni che mancano si contano sul calendario di chi guarda, anche subito dopo mezzanotte", () => {
  const zone = process.env.TZ;
  process.env.TZ = "Europe/Rome";
  try {
    assert.equal(daysTo("2026-12-25T10:00:00Z", "2026-12-23T23:42:00Z"), 1);
    assert.equal(daysTo("2026-12-25", "2026-12-24T12:00:00Z"), 1);
    assert.equal(daysTo("2026-03-30T10:00:00Z", "2026-03-28T10:00:00Z"), 2);
    assert.equal(daysTo("2026-12-20T10:00:00Z", "2026-12-24T10:00:00Z"), -4);
  } finally {
    if (zone === undefined) delete process.env.TZ;
    else process.env.TZ = zone;
  }
});
