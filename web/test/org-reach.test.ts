import { test } from "node:test";
import assert from "node:assert/strict";
import { createsRequests, opensGovernance, readsWholeOrg, writesWholeOrg } from "../src/lib/orgReach.ts";
import type { Me } from "../src/api/index.ts";

const me = (permissions: string[], org?: string[]): Me =>
  ({ active_tenant: { permissions, org_permissions: org } }) as unknown as Me;

test("chi legge solo alcune unità non legge tutta l'organizzazione", () => {
  // I permessi uniti (organizzazione + unità) non bastano: conta la parte sull'organizzazione.
  assert.equal(readsWholeOrg(me(["element.read", "element.write"], [])), false);
  assert.equal(readsWholeOrg(undefined), false);
});

test("chi ha la lettura o tutti i permessi sull'organizzazione la legge", () => {
  assert.equal(readsWholeOrg(me(["element.read"], ["element.read"])), true);
  assert.equal(readsWholeOrg(me(["*"], ["*"])), true);
  assert.equal(readsWholeOrg(me(["element.read"])), true);
});

test("Organi e sedute: chi siede in un organo, chi amministra, chi legge l'organizzazione; non chi legge alcune unità", () => {
  const seat = {
    active_tenant: { permissions: ["element.read"], org_permissions: [], committees: true },
  } as unknown as Me;
  assert.equal(opensGovernance(seat), true);
  assert.equal(opensGovernance(me(["tenant.admin"], ["tenant.admin"])), true);
  assert.equal(opensGovernance(me(["element.read"], ["element.read"])), true);
  assert.equal(opensGovernance(me(["element.read", "element.write"], [])), false);
});

test("crea richieste e progetti chi modifica sull'organizzazione, non chi modifica solo nelle sue unità", () => {
  assert.equal(writesWholeOrg(me(["element.read", "element.write"], [])), false);
  assert.equal(writesWholeOrg(me(["element.write"], ["element.write"])), true);
  assert.equal(writesWholeOrg(me(["*"], ["*"])), true);
});

test("apre richieste chi modifica sull'organizzazione o in una sua divisione, non chi modifica solo in un team", () => {
  const director = {
    active_tenant: {
      permissions: ["element.write"],
      org_permissions: [],
      request_units: [{ id: "d", name: "Divisione" }],
    },
  } as unknown as Me;
  assert.equal(createsRequests(director), true);
  assert.equal(createsRequests(me(["element.write"], [])), false);
  assert.equal(createsRequests(me(["element.write"], ["element.write"])), true);
  assert.equal(createsRequests(me(["request.open"], ["request.open"])), true);
  assert.equal(createsRequests(me(["request.open"], [])), false);
});
