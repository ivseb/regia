// Che cosa manca a un ciclo per essere firmato e riconosciuto: il progetto non è più l'unica strada.
import { test } from "node:test";
import assert from "node:assert/strict";
import { deliveryOf, missingLinks } from "../src/pages/test/context.ts";

const app = { id: "a", key: "ARC-1", title: "Ordini online" };
const project = { id: "p", key: "PRJ-1", title: "Portale" };
const bare = { kind: "acceptance" as const, project: null, change_number: "", application: null, version: "" };

test("a cycle asks for the project only when nothing else says what is delivered", () => {
  assert.deepEqual(missingLinks(bare), ["project", "change"]);
  assert.deepEqual(missingLinks({ ...bare, application: app }), ["project", "change"]);
  assert.deepEqual(missingLinks({ ...bare, application: app, version: "1.0.0" }), ["change"]);
  assert.deepEqual(missingLinks({ ...bare, change_number: "CHG-1" }), []);
  assert.deepEqual(missingLinks({ ...bare, project }), ["change"]);
  assert.deepEqual(missingLinks({ ...bare, kind: null, change_number: "CHG-1" }), ["kind"]);
});

test("the delivery of a cycle without project reads as application, version and change", () => {
  assert.equal(
    deliveryOf({ application: app, version: "1.0.0", change_number: "CHG-1" }),
    "Ordini online 1.0.0 · CHG-1",
  );
  assert.equal(deliveryOf({ application: null, version: "", change_number: "CHG-1" }), "CHG-1");
  assert.equal(deliveryOf({ application: app, version: "1.0.0", change_number: "" }), "Ordini online 1.0.0");
});
