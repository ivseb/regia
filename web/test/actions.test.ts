// Le regole di lettura di «Azioni» (src/lib/actions.ts): in che gruppo sta ogni cosa, i filtri e i passi.
import { test } from "node:test";
import assert from "node:assert/strict";
import type { Action, Actions, Run } from "../src/api/actionsApi.ts";
import type { App, Closure, Waiver } from "../src/api/postureApi.ts";
import { actionAreas, byTurn, chosen, entries, progress, targetOf, validateActions } from "../src/lib/actions.ts";

const app = (id: string, area = "A"): App =>
  ({ id, key: id, title: `App ${id}`, area_id: area, area, team: "", lead: "Rossi" }) as App;
const ask = (id: string, x: Partial<Action> = {}): Action =>
  ({
    id,
    kind: "reach",
    application: app(id),
    state: "sent",
    waits: "owner",
    due: "",
    asked_at: "2026-12-01T00:00:00Z",
    fixes: [],
    ...x,
  }) as Action;
const run = (id: string, status: string) => ({ id, application: app(id), status, at: "2026-12-02T00:00:00Z" }) as Run;
const all = (x: Partial<Actions>): Actions => ({
  at: "",
  asks: [],
  waivers: [],
  closures: [],
  decided: [],
  runs: [],
  secures: true,
  ...x,
});
const ids = (o: Actions) => byTurn(entries(o)).map((g) => [g.turn, g.items.map((e) => e.id)]);

test("ogni azione sta nel gruppo di chi deve muoversi", () => {
  const o = all({
    asks: [
      ask("corso"),
      ask("tardi", { late: true, due: "2026-12-02" }),
      ask("mia", { yours: true, late: true }),
      ask("fatta", { state: "done", waits: "check" }),
      ask("chiusa", { state: "closed", waits: "", late: true, closed_at: "2026-12-05T00:00:00Z" }),
    ],
    runs: [run("va", "running"), run("rotta", "failed")],
    waivers: [
      {
        id: "ev",
        application: app("w"),
        can_decide: true,
        packages: [],
        requested_at: "2026-12-01",
      } as unknown as Waiver,
    ],
  });
  assert.deepEqual(ids(o), [
    ["you", ["mia", "ev"].sort((a) => (a === "ev" ? -1 : 1))],
    ["late", ["tardi"]],
    ["check", ["fatta"]],
    ["going", ["corso", "va"]],
    ["closed", ["chiusa", "rotta"]],
  ]);
});

test("prima ciò che scade prima, le chiuse dall'ultima", () => {
  const o = all({
    asks: [
      ask("senza"),
      ask("dopo", { due: "2027-01-10" }),
      ask("prima", { due: "2027-01-02" }),
      ask("ieri", { state: "closed", closed_at: "2026-12-20T00:00:00Z" }),
      ask("vecchia", { state: "closed", closed_at: "2026-12-02T00:00:00Z" }),
    ],
  });
  assert.deepEqual(ids(o), [
    ["going", ["prima", "dopo", "senza"]],
    ["closed", ["ieri", "vecchia"]],
  ]);
});

test("filtri: testo, area e chi l'ha chiesta", () => {
  const list = entries(
    all({
      asks: [
        ask("uno", { by_you: true, fixes: [{ package: "spring" }] as Action["fixes"] }),
        ask("due", { application: app("due", "B") }),
      ],
    }),
  );
  assert.deepEqual(
    chosen(list, { q: "SPRÌNG" }).map((e) => e.id),
    ["uno"],
  );
  assert.deepEqual(
    chosen(list, { area: "B" }).map((e) => e.id),
    ["due"],
  );
  assert.deepEqual(
    chosen(list, { by: "me" }).map((e) => e.id),
    ["uno"],
  );
  assert.deepEqual(validateActions({ by: "altri", q: "" }), { q: undefined, area: undefined, by: undefined });
});

test("requests still waiting for an answer belong to who made them", () => {
  const waiver = (id: string, by_you: boolean) =>
    ({ id, application: app("w"), by_you, packages: [], requested_at: "2026-12-01" }) as unknown as Waiver;
  const closure = (id: string, by_you: boolean) =>
    ({ id, applications: [app("c")], by_you, at: "2026-12-01" }) as unknown as Closure;
  const list = entries(
    all({ waivers: [waiver("w1", true), waiver("w2", false)], closures: [closure("c1", true), closure("c2", false)] }),
  );
  assert.deepEqual(
    chosen(list, { by: "me" }).map((e) => e.id),
    ["w1", "c1"],
  );
});

test("search and area look at every application and package of an entry", () => {
  const closure = {
    id: "c1",
    applications: [app("uno", "A"), app("due", "B")],
    problem: "CVE-2026-1234",
    package: "log4j-core",
    at: "2026-12-01",
  } as unknown as Closure;
  const list = entries(all({ closures: [closure], runs: [{ ...run("r1", "failed"), package: "spring-web" } as Run] }));
  const found = (s: Parameters<typeof chosen>[1]) => chosen(list, s).map((e) => e.id);
  for (const q of ["log4j", "cve-2026-1234", "App due", "App uno"]) assert.deepEqual(found({ q }), ["c1"], q);
  assert.deepEqual(found({ q: "spring" }), ["r1"]);
  assert.deepEqual(found({ area: "B" }), ["c1"]);
  assert.deepEqual(
    actionAreas(list).map((a) => a.id),
    ["A", "B"],
  );
});

test("i passi: una correzione finisce con il controllo, una domanda con la lettura", () => {
  const at = (state: Action["state"], kind: Action["kind"] = "reach") => progress(ask("x", { state, kind }));
  assert.deepEqual(at("sent"), { step: 1, of: 4 });
  assert.deepEqual(at("back"), { step: 2, of: 4 });
  assert.deepEqual(at("unconfirmed"), { step: 3, of: 4 });
  assert.deepEqual(at("closed"), { step: 4, of: 4 });
  assert.deepEqual(at("answered", "release"), { step: 2, of: 3 });
  assert.equal(targetOf(ask("x", { kind: "release", deployment_id: "d1" })), "d1");
  assert.equal(targetOf(ask("x")), "x");
});
