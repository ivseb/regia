// Correzioni giudicate (src/pages/vulnerabilities/vulnFix.ts): stato della firma, motivi in ordine di peso, copertura
// persa, controlli del correttore e tabella della politica. `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import {
  missingBoxes,
  controlli,
  copertura,
  reasonsInOrder,
  peggiorato,
  levelWeight,
  signatureStatus,
} from "../src/pages/vulnerabilities/vulnFix.ts";

const fx = (
  p: Partial<{
    approval: string;
    verdict: string;
    approved_level: string;
    approvals: number;
    approvals_needed: number;
  }>,
) => ({
  approval: "none",
  verdict: "green",
  approved_level: "green",
  approvals: 0,
  approvals_needed: 0,
  ...p,
});

test("peso dei livelli: verde, giallo, rosso; il resto non conta", () => {
  assert.equal(levelWeight("green"), 0);
  assert.equal(levelWeight("yellow"), 1);
  assert.equal(levelWeight("red"), 2);
  assert.equal(levelWeight(""), -1);
  assert.equal(levelWeight(null), -1);
  assert.equal(levelWeight("viola"), -1);
});

test("firma: verde non serve, da firmare con le firme raccolte, firmata, respinta", () => {
  assert.deepEqual(signatureStatus(fx({})), { kind: "none" });
  assert.deepEqual(signatureStatus(fx({ approval: "pending", verdict: "red", approvals: 1, approvals_needed: 2 })), {
    kind: "pending",
    done: 1,
    needed: 2,
  });
  // Valori strani dal server: almeno una firma serve, le raccolte non superano quelle che servono.
  assert.deepEqual(signatureStatus(fx({ approval: "pending", verdict: "yellow", approvals: 5, approvals_needed: 0 })), {
    kind: "pending",
    done: 1,
    needed: 1,
  });
  assert.deepEqual(
    signatureStatus(fx({ approval: "pending", verdict: "yellow", approvals: -1, approvals_needed: 1 })),
    {
      kind: "pending",
      done: 0,
      needed: 1,
    },
  );
  assert.deepEqual(signatureStatus(fx({ verdict: "yellow", approved_level: "yellow" })), { kind: "signed" });
  assert.deepEqual(signatureStatus(fx({ verdict: "yellow", approved_level: "red" })), { kind: "signed" });
  // Ritirata prima della firma: il server dice «none» ma il livello firmato non copre il verdetto.
  assert.deepEqual(signatureStatus(fx({ verdict: "red", approved_level: "green" })), { kind: "none" });
  assert.deepEqual(signatureStatus(fx({ approval: "rejected", verdict: "red" })), { kind: "rejected" });
});

test("motivi: prima i rossi, poi i gialli; i verdi (e gli sconosciuti) sono informativi", () => {
  const r = reasonsInOrder([
    { level: "green", code: "recheck_ok" },
    { level: "yellow", code: "tests_fewer" },
    { level: "red", code: "strategy" },
    { level: "viola", code: "x" },
    { level: "red", code: "coverage" },
  ]);
  assert.deepEqual(
    r.pesano.map((x) => x.code),
    ["strategy", "coverage", "tests_fewer"],
  );
  assert.deepEqual(
    r.informativi.map((x) => x.code),
    ["recheck_ok", "x"],
  );
  assert.deepEqual(reasonsInOrder(null), { pesano: [], informativi: [] });
});

test("copertura: punti persi a un decimale, null se manca un dato", () => {
  assert.equal(copertura(80, 70), 10);
  assert.equal(copertura(80, 79.5), 0.5);
  assert.equal(copertura(71.2, 71.3), -0.1);
  assert.equal(copertura(80, 80), 0);
  assert.equal(copertura(null, 80), null);
  assert.equal(copertura(80, undefined), null);
  assert.equal(copertura(Number.NaN, 80), null);
});

test("controlli: solo le voci con un nome, esiti mancanti vuoti; peggiorato se riusciva e ora no", () => {
  assert.deepEqual(controlli(null), []);
  assert.deepEqual(controlli({ name: "test" }), []);
  const cs = controlli([
    { name: "test", before: "passed", after: "failed" },
    { name: "lint", after: "passed" },
    { before: "passed" },
    null,
    "x",
  ]);
  assert.deepEqual(cs, [
    { name: "test", before: "passed", after: "failed" },
    { name: "lint", before: "", after: "passed" },
  ]);
  assert.equal(peggiorato(cs[0]), true);
  assert.equal(peggiorato(cs[1]), false);
  assert.equal(peggiorato({ name: "x", before: "skipped", after: "failed" }), false);
});

test("politica: le caselle vuote o non valide della tabella", () => {
  const classes = ["update", "major"];
  const crits = ["low", "high"];
  assert.deepEqual(
    missingBoxes({ update: { low: "green", high: "green" }, major: { low: "yellow", high: "red" } }, classes, crits),
    [],
  );
  assert.deepEqual(missingBoxes({ update: { low: "green", high: "" }, major: { low: "blu" } }, classes, crits), [
    "update/high",
    "major/low",
    "major/high",
  ]);
  assert.deepEqual(missingBoxes(null, ["update"], ["low"]), ["update/low"]);
});
