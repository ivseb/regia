import { test } from "node:test";
import assert from "node:assert/strict";
import { readsWholeOrg } from "../src/orgReach.ts";
import type { Me } from "../src/api.ts";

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
