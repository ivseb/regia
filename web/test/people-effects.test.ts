// Conferme di unità, gruppi e ruoli: chi perde che cosa si legge prima.
import assert from "node:assert/strict";
import { test } from "node:test";
import type { AdminGroup } from "../src/api/adminApi";
import { loadApplicationLanguage, setLang } from "../src/i18n/core.ts";
import {
  deleteRoleEffects,
  leaveGroupEffects,
  unassignGroupEffects,
  unassignPersonEffects,
} from "../src/pages/admin/roleEffects.ts";
import { archiveBlock, archiveUnitEffects, removePersonEffects } from "../src/pages/organization/unitEffects.ts";

await setLang("it", false);
await loadApplicationLanguage("it");

const holder = (id: string) => ({ assignment_id: `a-${id}`, id, name: id.toUpperCase() });
const group = (id: string, members: string[], roles: string[] = []) =>
  ({ id, name: id, members: members.map(holder), roles: roles.map(holder) }) as unknown as AdminGroup;

test("a unit with active units below can't be archived, and says which", () => {
  const c = { children: ["Canali", "Casse"], open_work: 0, budgets: [] };
  assert.match(archiveBlock(c), /le 2 unità che stanno sotto: Canali, Casse/);
  assert.equal(archiveBlock({ ...c, children: [] }), "");
});

test("archiving a unit lists people, manager, open work and money, and skips what is not there", () => {
  const full = archiveUnitEffects(
    { members: 12, manager_name: "Anna Verdi" },
    { children: [], open_work: 1, budgets: [{ period: "2027", amount_cents: 12000000 }] },
    (c) => `${c / 100} €`,
  );
  assert.equal(full.length, 5);
  assert.match(full[0], /Le 12 persone/);
  assert.match(full[1], /Anna Verdi/);
  assert.match(full[2], /^1 lavoro/);
  assert.match(full[3], /120000 € \(2027\)/);
  const empty = archiveUnitEffects(
    { members: 0, manager_name: null },
    { children: [], open_work: 0, budgets: [] },
    String,
  );
  assert.equal(empty.length, 1);
});

test("only removing the manager needs a warning: the unit is left without one", () => {
  assert.match(removePersonEffects({ name: "Casse" }, { name: "Anna", role: "manager" })[0], /«Casse» resta senza/);
  assert.deepEqual(removePersonEffects({ name: "Casse" }, { name: "Ugo", role: "member" }), []);
});

test("leaving a group names the roles that come from it", () => {
  assert.match(leaveGroupEffects(group("g", ["ugo"], ["editor", "pmo"]), "Ugo")[0], /perde i ruoli .*«EDITOR», «PMO»/);
  assert.deepEqual(leaveGroupEffects(group("g", ["ugo"]), "Ugo"), []);
});

test("removing a role from a group counts only who has it from nowhere else", () => {
  const groups = [group("a", ["ugo", "eva", "leo"]), group("b", ["eva"])];
  const role = { name: "Editor", members: [holder("leo")], groups: [holder("a"), holder("b")] };
  assert.match(unassignGroupEffects(role, "a", groups)[0], /^1 persona del gruppo/);
  assert.match(unassignPersonEffects(role, holder("eva"), groups)[0], /lo mantiene .*«a», «b»/);
  assert.deepEqual(unassignPersonEffects(role, holder("zoe"), groups), []);
});

test("deleting a role says how many people lose it and which units gave it", () => {
  assert.match(deleteRoleEffects({ people: 0, units: [] })[0], /nessuno/);
  const out = deleteRoleEffects({ people: 31, units: ["Casse"] });
  assert.match(out[0], /^31 persone/);
  assert.match(out[1], /«Casse»/);
});
