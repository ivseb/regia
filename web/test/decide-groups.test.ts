// «Da decidere»: un gruppo sta tutto insieme anche quando l'elenco è diviso in pagine.
import { test } from "node:test";
import assert from "node:assert/strict";
import { byGroup, inGroups } from "../src/pages/devsecops/decideGroups.ts";

test("groups are ordered before the list is split into pages", () => {
  // L'ordine del server è per urgenza: le voci dello stesso prodotto sono sparse.
  const items = ["Zeta", "Alfa", "Beta", "Alfa", "Zeta", "Beta"].map((app, n) => ({ app, n }));
  const rows = inGroups(items, (x) => x.app);
  const page = (i: number) => [...byGroup(rows.slice(i * 3, i * 3 + 3), (x) => x.app).keys()];
  assert.deepEqual(page(0), ["Alfa", "Beta"]);
  assert.deepEqual(page(1), ["Beta", "Zeta"]);
  assert.deepEqual(
    rows.map((x) => x.n),
    [1, 3, 2, 5, 0, 4],
  );
});
