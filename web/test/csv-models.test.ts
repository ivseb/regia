// I modelli scaricabili degli import devono passare così come sono: `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import { csvModel } from "../src/configHub/csvModels.ts";

// I valori che l'import riconosce in classificazione_dati (internal/modules/architecture/import.go).
const DATA_KINDS = ["personali", "particolari", "giudiziari", "finanziari", "credenziali", "nessuno"];

test("l'esempio delle applicazioni usa tipi di dati che l'import accetta", () => {
  const { header, rows } = csvModel("applications");
  const column = header.indexOf("classificazione_dati");
  for (const row of rows)
    for (const kind of row[column].split("|")) assert.ok(DATA_KINDS.includes(kind), `tipo di dati «${kind}»`);
});

test("ogni riga d'esempio ha tante colonne quante le intestazioni", () => {
  for (const kind of ["work", "applications", "costs", "organization", "groups"] as const) {
    const { header, rows } = csvModel(kind);
    for (const row of rows) assert.equal(row.length, header.length, kind);
  }
});
