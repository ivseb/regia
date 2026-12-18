// Triage delle vulnerabilità e orologio per fase (src/vulnTriage.ts): durate in parole, barra
// delle fasi, ambito delle dichiarazioni, EPSS, date e controllo del modulo. `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import {
  MIN_PERCENTO,
  ambito,
  corpoDichiarazione,
  durata,
  epssPercento,
  faseInCorso,
  giorniAlla,
  legendaFasi,
  mancaNelModulo,
  piuGiorni,
  segmentiFasi,
  type Fasi,
} from "../src/vulnTriage.ts";

const fasi = (t: number, f: number, a: number, r: number, current = "done"): Fasi => ({
  triage_hours: t,
  fix_hours: f,
  approval_hours: a,
  release_hours: r,
  current,
});
const somma = (xs: { percento: number }[]) => Math.round(xs.reduce((s, x) => s + x.percento, 0) * 10) / 10;

test("durate: meno di un'ora, ore fino a 48, poi giorni", () => {
  assert.deepEqual(durata(null), { unit: "none" });
  assert.deepEqual(durata(undefined), { unit: "none" });
  assert.deepEqual(durata(-3), { unit: "none" });
  assert.deepEqual(durata(Number.NaN), { unit: "none" });
  assert.deepEqual(durata(0), { unit: "lt1h" });
  assert.deepEqual(durata(0.6), { unit: "lt1h" });
  assert.deepEqual(durata(1), { unit: "hours", n: 1 });
  assert.deepEqual(durata(5.4), { unit: "hours", n: 5 });
  assert.deepEqual(durata(47.9), { unit: "hours", n: 48 });
  assert.deepEqual(durata(48), { unit: "days", n: 2 });
  assert.deepEqual(durata(120.2), { unit: "days", n: 5 });
});

test("barra: le fasi a zero non occupano spazio, la somma fa 100", () => {
  assert.deepEqual(segmentiFasi(fasi(0, 0, 0, 0)), []);
  const una = segmentiFasi(fasi(10, 0, 0, 0, "triage"));
  assert.deepEqual(una, [{ fase: "triage", ore: 10, percento: 100, inCorso: true }]);
  const due = segmentiFasi(fasi(24, 0, 0, 72));
  assert.deepEqual(
    due.map((s) => [s.fase, s.percento]),
    [
      ["triage", 25],
      ["release", 75],
    ],
  );
  assert.ok(due.every((s) => !s.inCorso));
  const tre = segmentiFasi(fasi(1, 1, 1, 0, "approval"));
  assert.equal(somma(tre), 100);
  assert.deepEqual(
    tre.map((s) => s.inCorso),
    [false, false, true],
  );
});

test("barra: una fase breve resta visibile con la larghezza minima", () => {
  const s = segmentiFasi(fasi(0.5, 200, 0, 0, "fix"));
  assert.equal(s[0].fase, "triage");
  assert.equal(s[0].percento, MIN_PERCENTO);
  assert.equal(s[1].percento, 100 - MIN_PERCENTO);
  assert.equal(somma(segmentiFasi(fasi(0.2, 0.3, 100, 300))), 100);
  // Valori negativi o assenti contano zero.
  assert.deepEqual(
    segmentiFasi(fasi(-4, 8, 0, 0)).map((x) => x.fase),
    ["fix"],
  );
});

test("fase in corso e legenda: l'eccezione e la chiusura non sono fasi", () => {
  assert.equal(faseInCorso("fix"), "fix");
  assert.equal(faseInCorso("exception"), null);
  assert.equal(faseInCorso("done"), null);
  assert.equal(faseInCorso(undefined), null);
  // Appena presa in carico: la correzione è in corso anche con zero ore.
  assert.deepEqual(legendaFasi(fasi(30, 0, 0, 0, "fix")), [
    { fase: "triage", ore: 30, inCorso: false },
    { fase: "fix", ore: 0, inCorso: true },
  ]);
  assert.deepEqual(legendaFasi(fasi(0, 0, 0, 0, "done")), []);
});

test("ambito: tutte le applicazioni o una, con o senza pacchetto", () => {
  assert.deepEqual(ambito({}), { kind: "all", app: "", pkg: "" });
  assert.deepEqual(ambito({ package: "lodash" }), { kind: "allPkg", app: "", pkg: "lodash" });
  assert.deepEqual(ambito({ application: "Sinistri", application_key: "APP-3" }), {
    kind: "app",
    app: "Sinistri",
    pkg: "",
  });
  assert.deepEqual(ambito({ application: null, application_key: "APP-3", package: " express " }), {
    kind: "appPkg",
    app: "APP-3",
    pkg: "express",
  });
});

test("EPSS in percentuale: intera da 10%, al decimo sotto, minimo 0,1", () => {
  assert.equal(epssPercento(null), null);
  assert.equal(epssPercento(1.2), null);
  assert.equal(epssPercento(-0.1), null);
  assert.deepEqual(epssPercento(0.9), { n: 90, meno: false });
  assert.deepEqual(epssPercento(0.1234), { n: 12, meno: false });
  assert.deepEqual(epssPercento(0.0123), { n: 1.2, meno: false });
  assert.deepEqual(epssPercento(0), { n: 0, meno: false });
  assert.deepEqual(epssPercento(0.00004), { n: 0.1, meno: true });
});

test("date: giorno locale e giorni alla scadenza troncati", () => {
  const now = new Date(2026, 11, 3, 23, 30);
  assert.equal(piuGiorni(0, now), "2026-12-03");
  assert.equal(piuGiorni(1, now), "2026-12-04");
  assert.equal(piuGiorni(29, now), "2027-01-01");
  assert.equal(giorniAlla(null, now), null);
  assert.equal(giorniAlla("non è una data", now), null);
  assert.equal(giorniAlla(new Date(now.getTime() + 2.5 * 86_400_000).toISOString(), now), 2);
  assert.equal(giorniAlla(new Date(now.getTime() - 1.5 * 86_400_000).toISOString(), now), -1);
});

test("modulo di triage: cosa manca e il corpo della richiesta", () => {
  const now = new Date(2026, 11, 3, 10, 0);
  const ok = {
    status: "not_affected" as const,
    scope: "app-1",
    justification: "component_not_present",
    note: "Non lo usiamo",
    until: piuGiorni(180, now),
  };
  assert.deepEqual(mancaNelModulo(ok, 366, now), []);
  assert.deepEqual(mancaNelModulo({ ...ok, status: "", scope: "", note: "  " }, 366, now), ["status", "scope", "note"]);
  assert.deepEqual(mancaNelModulo({ ...ok, justification: "" }, 366, now), ["justification"]);
  assert.deepEqual(mancaNelModulo({ ...ok, status: "affected", justification: "" }, 366, now), []);
  assert.deepEqual(mancaNelModulo({ ...ok, until: piuGiorni(0, now) }, 366, now), ["until"]);
  assert.deepEqual(mancaNelModulo({ ...ok, until: piuGiorni(367, now) }, 366, now), ["until"]);
  assert.deepEqual(mancaNelModulo({ ...ok, until: "3/12/2027" }, 366, now), ["until"]);

  assert.deepEqual(corpoDichiarazione("CVE-2026-1", "", { ...ok, scope: "*" }), {
    cve: "CVE-2026-1",
    status: "not_affected",
    justification: "component_not_present",
    note: "Non lo usiamo",
    until: ok.until,
  });
  assert.deepEqual(corpoDichiarazione("CVE-2026-1", "lodash", { ...ok, status: "affected", note: " sì " }), {
    cve: "CVE-2026-1",
    package: "lodash",
    application: "app-1",
    status: "affected",
    note: "sì",
    until: ok.until,
  });
});
