// Progetti: avvio di un work package dietro il cancello chiuso di una fase precedente. «Avvia» è già
// bloccato (per chi amministra si fa solo d'ufficio, con la motivazione), con il motivo e «Chiedi l'approvazione del cancello», che porta al piano; nel piano il
// cancello si legge «da chiedere» (non più «aperto»). I dati si preparano via API come amministratore.
import { test, expect } from "@playwright/test";
import { apiAs, call, login, uniq } from "../fixtures";

type Phase = { id: string; name: string };

test("«Avvia» dietro un cancello da chiedere è bloccato e porta al piano", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const project = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Cancello all'avvio"),
    template: "mixed",
  });
  const phases = (await call<{ phases: Phase[] }>(req, "GET", `/api/v1/projects/${project.key}/plan`)).phases;
  await call(req, "PATCH", `/api/v1/plan-phases/${phases[0].id}`, { gate_enabled: true });
  const wp = await call<{ key: string }>(req, "POST", `/api/v1/projects/${project.key}/items`, {
    kind: "work_package",
    title: "Realizzazione portale",
    delivery_mode: "waterfall",
    phase_id: phases[1].id,
  });
  await req.dispose();

  await login(page, "admin");
  await page.goto(`/e/${wp.key}`);
  // L'amministratore non è respinto: «Avvia» resta attivo d'ufficio, con l'avviso e la motivazione da scrivere
  // (engine/by_admin.go). Chi non amministra lo trova disabilitato.
  const avvia = page.getByRole("button", { name: "Avvia", exact: true });
  await expect(avvia).toBeEnabled();
  await expect(page.getByTestId("passaggio-scavalca").first()).toContainText("d'ufficio");
  await avvia.click();
  await expect(page.getByTestId("ufficio-scavalca")).toContainText("Stai agendo d'ufficio");
  await page
    .locator("form", { has: page.getByTestId("ufficio-scavalca") })
    .getByRole("button", { name: "Annulla" })
    .click();
  const motivo = page.getByText(
    `La fase «${phases[0].name}» ha un cancello da approvare prima di andare avanti: l'approvazione non è ancora stata chiesta.`,
  );
  await expect(motivo.first()).toBeVisible();
  await page.getByRole("button", { name: "Chiedi l'approvazione del cancello" }).first().click();
  await expect(page).toHaveURL(new RegExp(`/progetti/${project.key}/piano`));
  await expect(page.getByText("cancello: da chiedere").first()).toBeVisible();
  await expect(page.getByText("cancello: aperto")).toHaveCount(0);
});
