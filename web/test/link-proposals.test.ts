// Collegamenti: si sceglie e si conferma solo ciò che il filtro lascia in vista.
import { test } from "node:test";
import assert from "node:assert/strict";
import { proposals } from "../src/pages/devsecops/linkProposals.ts";

test("only the proposals in view are chosen and confirmed", () => {
  const visible = [
    { id: "a", status: "suggested" },
    { id: "b", status: "confirmed" },
    { id: "c", status: "suggested" },
  ];
  assert.deepEqual(proposals(visible, ["a", "hidden", "b"]), { proposed: ["a", "c"], picked: ["a"] });
});
