// «Pianifica il rilascio» da un blocco del gate porta l'ambiente come lo conoscono i dati.
import { test } from "node:test";
import assert from "node:assert/strict";
import { planSearchFromGate } from "../src/pages/devsecops/gatePlanLink.ts";

test("planning from a gate decision keeps the environment key, not its displayed name", () => {
  const application = { id: "a1", key: "APP-1", code: "SIN", name: "Sinistri" };
  const search = planSearchFromGate({ application, version: "4.1.0", environment: "production" } as never);
  assert.deepEqual(search, { plan: true, application: "a1", version: "4.1.0", environment: "production" });
});
