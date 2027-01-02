// Scadenze, rischi, fornitori e graduatoria: i filtri stanno nell'indirizzo e un elenco vuoto dice che è il filtro.
import { expect, test } from "@playwright/test";
import { call, login, scegli, uniq } from "../fixtures";

test("deadlines keep their filters in the address", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/deadlines");
  await expect(page.getByTestId("scadenze")).toBeVisible();
  const status = page.getByTestId("scadenze-stato");
  test.skip((await status.count()) === 0, "nessuna scadenza nei dati di prova");
  await scegli(status, { value: "late" });
  await expect(page).toHaveURL(/status=late/);
  await page.reload();
  await expect(status).toHaveAttribute("data-value", "late");
  // Un organo che non ha scadenze resta scelto e in vista, e si può togliere.
  await page.goto("/deadlines?body=nessuno");
  await expect(page.getByText("Con questi filtri non c'è nulla in scadenza.")).toBeVisible();
  const body = page.getByTestId("scadenze-organo");
  await expect(body).toContainText("Un organo senza scadenze");
  await scegli(body, { value: "" });
  await expect(page).not.toHaveURL(/body=/);
});

test("suppliers are searched from the address, and an empty answer blames the filter", async ({ page }) => {
  await login(page, "admin");
  const name = uniq("Fornitore Filtri");
  await call(page.request, "POST", "/api/v1/ict/providers", { name, legal_name: name });
  await page.goto("/risks?tab=providers");
  await page.getByPlaceholder("nome, ragione sociale o LEI").fill(name);
  await expect(page).toHaveURL(/search=/);
  await expect(page.getByRole("cell", { name }).first()).toBeVisible();
  await page.reload();
  await expect(page.getByPlaceholder("nome, ragione sociale o LEI")).toHaveValue(name);
  await page.getByRole("checkbox", { name: "solo critici" }).check();
  await expect(page.getByText("Nessun risultato. Prova a cambiare i filtri.")).toBeVisible();
});

test("a period turned upside down is explained instead of showing zeros", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/dashboard?from=2026-06-30&to=2026-01-01");
  await expect(page.getByText(/La data «al» viene prima della data «dal»/)).toBeVisible();
});
