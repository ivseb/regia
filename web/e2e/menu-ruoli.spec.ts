// Verifica Voltaria: il menu del revisore legge tutto (G17) e «Organi e sedute» non sparisce all'amministratore (G3).
import { expect, test } from "@playwright/test";
import { mkdirSync } from "node:fs";
import { expectNoHorizontalScroll, login } from "./fixtures";

const NAV = "Navigazione principale";
const SHOTS = process.env.E2E_SHOTS ?? "test-results/schermate/voltaria-c";

test("il revisore trova Richieste, Portafoglio, Progetti e Finanza e budget, in sola lettura", async ({ page }) => {
  await login(page, "revisore");
  const me = await page.request.get("/api/v1/me").then((r) => r.json());
  expect(me.active_tenant.menu_profile).toBe("auditor");
  expect(me.active_tenant.permissions).toContain("finance.read");
  expect(me.active_tenant.permissions).not.toContain("finance.write");
  await page.goto("/conformita");
  const nav = page.getByRole("navigation", { name: NAV });
  for (const name of ["Richieste", "Portafoglio", "Progetti", "Finanza e budget", "Rischi e conformità", "Registro di audit"]) {
    await expect(nav.getByRole("link", { name, exact: true }), name).toBeVisible();
  }
  // Niente da creare: le azioni restano fuori dal menu.
  for (const name of ["Nuova richiesta", "Nuovo progetto"]) await expect(nav.getByRole("link", { name, exact: true }), name).toHaveCount(0);

  // «Finanza e budget» si apre: prima rispondeva «riservata a chi ha il ruolo Finanza».
  await nav.getByRole("link", { name: "Finanza e budget", exact: true }).click();
  await expect(page).toHaveURL(/\/finanza/);
  await expect(page.getByText(/riservata a chi ha il ruolo Finanza/)).toHaveCount(0);
  await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
  mkdirSync(SHOTS, { recursive: true });
  await page.screenshot({ path: `${SHOTS}/revisore-finanza-1400.png`, fullPage: true });

  // Richieste e Progetti si leggono, senza pulsanti per scrivere.
  await nav.getByRole("link", { name: "Richieste", exact: true }).click();
  await expect(page).toHaveURL(/\/richieste/);
  await expect(page.getByRole("link", { name: /Nuova richiesta/ })).toHaveCount(0);
  await page.screenshot({ path: `${SHOTS}/revisore-richieste-1400.png`, fullPage: true });
  await nav.getByRole("link", { name: "Progetti", exact: true }).click();
  await expect(page).toHaveURL(/\/progetti/);
  await expect(page.getByRole("link", { name: /Nuovo progetto/ })).toHaveCount(0);
  await page.screenshot({ path: `${SHOTS}/revisore-progetti-1400.png`, fullPage: true });

  // Il costo non si scrive: la lettura sì.
  const costo = await page.request.post("/api/v1/finance/costs", { data: { amount_cents: 100, description: "prova" } });
  expect(costo.status()).toBe(403);
  expect((await page.request.get("/api/v1/finance/overview")).status()).toBe(200);

  // Telefono: il menu non esce dallo schermo.
  await page.setViewportSize({ width: 375, height: 800 });
  await page.goto("/finanza");
  await expect(page.getByRole("heading", { level: 1, name: "Finanza e budget" })).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: `${SHOTS}/revisore-finanza-375.png`, fullPage: true });
});

test("l'amministratore vede sempre «Organi e sedute», anche senza sedere in un organo", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/cabina");
  const nav = page.getByRole("navigation", { name: NAV });
  await expect(nav.getByRole("link", { name: "Organi e sedute", exact: true })).toBeVisible();
  await expect(nav.getByRole("link", { name: "Portafoglio", exact: true })).toBeVisible();
  await nav.getByRole("link", { name: "Organi e sedute", exact: true }).click();
  await expect(page).toHaveURL(/\/governance/);
});
