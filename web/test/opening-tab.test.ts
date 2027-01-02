// La scheda con cui si apre un elemento quando il link non ne indica una.
import { test } from "node:test";
import assert from "node:assert/strict";
import { openingTab } from "../src/pages/elements/openingTab.ts";

const keys = (...k: string[]) => k.map((key) => ({ key })) as Parameters<typeof openingTab>[1];
const REQUEST = keys("overview", "activity", "analysis", "status", "approvals", "attachments");
const request = (my_roles: string[], reported = false) =>
  ({ element: { type: "business_request" }, my_roles, demand: { reported } }) as Parameters<typeof openingTab>[0];

test("chi lavora la richiesta grazie a un gruppo la apre sulla sintesi, anche se l'ha scritta lui", () => {
  assert.equal(openingTab(request(["demand_manager", "requester"]), REQUEST, false), "overview");
  assert.equal(openingTab(request(["demand_manager", "requester"], true), REQUEST, false), "overview");
});

test("chi ha solo chiesto arriva agli status report quando ce n'è uno, non prima", () => {
  assert.equal(openingTab(request(["requester"]), REQUEST, false), "overview");
  assert.equal(openingTab(request(["requester", "business_owner"], true), REQUEST, false), "status");
});

test("chi deve decidere arriva alla decisione, chi segue un commento all'attività", () => {
  assert.equal(openingTab(request(["sponsor"]), REQUEST, true), "approvals");
  assert.equal(openingTab(request(["sponsor"]), REQUEST, true, "#commenti"), "activity");
});

test("chi valuta apre i requisiti, chi non ha ruoli la sintesi", () => {
  assert.equal(openingTab(request(["reviewer"]), [...REQUEST, ...keys("requirements")], false), "requirements");
  assert.equal(openingTab(request([]), REQUEST, false), "overview");
});
