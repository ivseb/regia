// «Ambienti»: i filtri delle installazioni stanno nell'indirizzo e la ricerca trova anche chi è tenuto da parte.
import { test } from "node:test";
import assert from "node:assert/strict";
import { matrixRows, validateEnvironmentsSearch, withKind } from "../src/pages/devsecops/environmentsSearch.ts";

const clean = (o: object) => JSON.parse(JSON.stringify(o)) as object;

test("the address keeps the filters of the installations list", () => {
  const s = { view: "installations", q: "shop", environment: "prod", exposure: "internet", team: "none", retired: "1" };
  assert.deepEqual(clean(validateEnvironmentsSearch(s)), { ...s, retired: true });
  assert.deepEqual(clean(validateEnvironmentsSearch({ ...s, view: undefined, kind: "all" })), { kind: "all" });
});

test("choosing the starting environments again is not a filter", () => {
  assert.equal(withKind({}, "production").kind, undefined);
  assert.equal(withKind({}, "others").kind, "others");
  assert.equal(withKind({ app: "APP-1" }, "all").kind, undefined);
  assert.equal(withKind({ app: "APP-1" }, "production").kind, "production");
});

test("searching looks at every application, also those without problems", () => {
  const quiet = { title: "Magazzino", ref: "APP-2", services: [{ name: "mag-api" }] };
  const loud = { title: "Negozio", ref: "APP-1", services: [{ name: "shop-api" }] };
  assert.deepEqual(matrixRows([loud, quiet], [loud], ""), [loud]);
  assert.deepEqual(matrixRows([loud, quiet], [loud], "mag-"), [quiet]);
  assert.deepEqual(matrixRows([loud, quiet], [loud], "APP-1"), [loud]);
});
