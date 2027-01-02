// Le righe di chi forza più passaggi (src/pages/elements/override-lines.ts).
import { test } from "node:test";
import assert from "node:assert/strict";
import { byRole } from "../src/pages/elements/override-lines.ts";

test("transitions of the same role stay together, in the order they are shown", () => {
  assert.deepEqual(
    byRole([
      { label: "Approva", roles: "Sponsor" },
      { label: "Rimanda", roles: "Demand manager" },
      { label: "Respingi", roles: "Sponsor" },
    ]),
    [
      { roles: "Sponsor", labels: ["Approva", "Respingi"] },
      { roles: "Demand manager", labels: ["Rimanda"] },
    ],
  );
  assert.deepEqual(byRole([]), []);
});
