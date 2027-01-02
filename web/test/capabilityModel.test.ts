import assert from "node:assert/strict";
import { test } from "node:test";
import type { Capability } from "../src/api/eaApi";
import { capabilityMatches } from "../src/pages/ea/capabilityModel.ts";

test("a capability is found by its own words, its path and the name of an application that covers it", () => {
  const c = {
    key: "CAP-1",
    name: "Incassi",
    code: null,
    path: ["Finanza"],
    applications: [{ code: "PAY", name: "Portale pagamenti" }],
  } as unknown as Capability;
  for (const term of ["incassi", "finanza", "pay", "portale pag", " Pagamenti "])
    assert.ok(capabilityMatches(c, term), term);
  assert.ok(!capabilityMatches(c, "sinistri"));
});
