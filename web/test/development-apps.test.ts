// Sviluppo: il menu Applicazione offre anche chi ha solo aggiornamenti.
import { test } from "node:test";
import assert from "node:assert/strict";
import { developmentApps } from "../src/pages/devsecops/developmentApps.ts";

test("applications with only updates can be chosen", () => {
  const branches = [{ application_ref: "APP-1", application: "Polizze", name: "pol-api" }];
  const updates = [
    { application_ref: "APP-1", service: "pol-api" },
    { application_ref: "APP-2", service: "mag-api" },
    { application_ref: null, service: "sciolto" },
  ];
  assert.deepEqual(developmentApps(branches, updates), [
    ["APP-2", "mag-api"],
    ["APP-1", "Polizze"],
  ]);
});
