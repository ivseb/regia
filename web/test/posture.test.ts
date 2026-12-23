import { test } from "node:test";
import assert from "node:assert/strict";
import type { App, Posture, Waiver } from "../src/api/postureApi.ts";
import {
  addDays,
  attacked,
  count,
  csv,
  daysUntil,
  expiring,
  expiryAction,
  filterQuery,
  fromQuery,
  matches,
  onTime,
  outdated,
  requests,
  validatePosture,
} from "../src/lib/posture.ts";

const month = (m: string, due: number, on_time: number) => ({ month: m, due, on_time });
const waiver = (id: string, pending: boolean) => ({ id, pending, can_decide: pending }) as Waiver;

test("una richiesta già accanto a un problema usato in attacchi non si conta due volte", () => {
  const o = {
    exploited: [{ problems: [{ waiver: "a" }, {}] }],
    waivers: [waiver("a", true), waiver("b", true), waiver("c", false)],
  } as unknown as Posture;
  assert.deepEqual(
    requests(o).map((w) => w.id),
    ["b"],
  );
  assert.deepEqual(
    expiring(o).map((w) => w.id),
    ["c"],
  );
  assert.equal(count(o, "exploited"), 1);
});

test("un rischio accettato prima di sapere degli attacchi si rivede, e la sua applicazione viene prima", () => {
  const app = (id: string) => ({ id }) as App;
  const w = { ...waiver("a", false), application: app("x"), newly_exploited: true };
  const o = { exploited: [], waivers: [w] } as unknown as Posture;
  assert.equal(outdated(w), true);
  assert.equal(outdated({ ...w, pending: true }), false);
  assert.equal(outdated({ ...w, newly_exploited: false, lost_protection: "WAF" }), true);
  assert.equal(attacked(o, app("x")), true);
  assert.equal(attacked(o, app("y")), false);
});

test("la quota in tempo si confronta con un periodo lungo uguale, e senza scadenze non c'è", () => {
  const trend = [
    month("2026-08", 10, 5),
    month("2026-09", 0, 0),
    month("2026-10", 4, 3),
    month("2026-11", 6, 3),
    month("2026-12", 10, 9),
  ];
  assert.deepEqual(onTime(trend, 30).now, { due: 10, onTime: 9, pct: 90 });
  assert.equal(onTime(trend, 30).before.pct, 50);
  assert.deepEqual(onTime(trend, 90).now, { due: 20, onTime: 15, pct: 75 });
  assert.equal(onTime([month("2026-12", 0, 0)], 30).now.pct, null);
  assert.equal(onTime(trend, 365).before.pct, null);
});

test("una vista salvata riporta gli stessi filtri e niente altro", () => {
  const s = validatePosture({
    area: "x",
    supplier: "-",
    all: "1",
    days: "90",
    open: "coverage",
    report: 1,
    altro: "no",
  });
  assert.deepEqual(s, { area: "x", supplier: "-", all: true, days: 90, open: "coverage", report: true });
  assert.deepEqual(fromQuery(filterQuery(s)), { ...s, open: undefined, report: undefined });
  assert.equal(validatePosture({ days: "30" }).days, undefined);
  assert.equal(validatePosture({ days: "7", open: "boh" }).open, undefined);
});

test("il foglio di calcolo protegge separatori e formule", () => {
  assert.equal(csv([["Area; nord", 'detta "A"', "=1+1", 3]]), '\ufeff"Area; nord";"detta ""A""";\'=1+1;3\r\n');
});

test("un'applicazione si trova senza badare ad accenti, maiuscole e ordine delle parole", () => {
  assert.ok(matches("Portale Attività clienti", "clienti attivita"));
  assert.ok(matches("Portale", "  "));
  assert.ok(!matches("Portale fornitori", "portale clienti"));
});

test("le date si spostano senza fuso orario", () => {
  assert.equal(addDays("2026-12-30", 3), "2027-01-02");
  assert.equal(daysUntil("2026-12-25", new Date(2026, 11, 22, 23, 30)), 3);
  assert.equal(daysUntil(""), 0);
});

test("il pulsante di un rischio in scadenza non promette ciò che non si può fare", () => {
  assert.equal(expiryAction({ can_renew: true, can_revoke: true }), "posture.a.renew");
  assert.equal(expiryAction({ can_renew: true, can_revoke: false }), "posture.a.renewOnly");
  assert.equal(expiryAction({ can_renew: false, can_revoke: true }), "posture.a.closeOnly");
});
