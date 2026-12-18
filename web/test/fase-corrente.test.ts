// La fase corrente del piano (pages/progetti/faseCorrente.ts): la stessa per la testata del progetto, la Panoramica
// e il riquadro «Il progetto» del portale.
import { test } from "node:test";
import assert from "node:assert/strict";
import { currentPhase } from "../src/pages/progetti/faseCorrente.ts";

const fase = (
  name: string,
  ordinal: number,
  gate: "" | "open" | "pending" | "approved" | "rejected",
  progress = 0,
) => ({
  name,
  ordinal,
  gate_enabled: gate !== "",
  gate_status: gate || "open",
  progress,
});

test("la fase corrente è la prima non chiusa, anche se le fasi arrivano in disordine", () => {
  const fasi = [fase("Sviluppo", 3, "open"), fase("Analisi", 1, "approved"), fase("Disegno", 2, "open")];
  assert.equal(currentPhase(fasi)?.name, "Disegno");
});

test("una fase prima di un cancello approvato è alle spalle, anche se non è al 100%", () => {
  const fasi = [fase("Analisi", 1, "", 40), fase("Disegno", 2, "approved"), fase("Sviluppo", 3, "")];
  assert.equal(currentPhase(fasi)?.name, "Sviluppo");
});

test("senza cancello la fase si chiude al 100%; col cancello resta corrente finché non è approvato", () => {
  assert.equal(currentPhase([fase("Analisi", 1, "", 100), fase("Disegno", 2, "", 20)])?.name, "Disegno");
  assert.equal(currentPhase([fase("Analisi", 1, "pending", 100), fase("Disegno", 2, "")])?.name, "Analisi");
});

test("a piano concluso (o senza fasi) non c'è una fase corrente", () => {
  assert.equal(currentPhase([fase("Analisi", 1, "approved"), fase("Rilascio", 2, "", 100)]), null);
  assert.equal(currentPhase([]), null);
});
