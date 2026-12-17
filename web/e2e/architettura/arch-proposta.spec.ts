import { test, expect } from "@playwright/test";
import { expectNoHorizontalScroll, login, scegli } from "../fixtures";

test("una proposta si può confrontare e riaprire senza registrare sistemi nel catalogo", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/architettura/diagrammi");
  const form = page.getByRole("form", { name: "Disegna a mano" });
  await form.getByLabel("Nome").fill("Flusso rinnovo " + Date.now());
  await form.getByRole("button", { name: "Crea il diagramma" }).click();
  const modes = page.getByRole("group", { name: "Origine e confronto" });
  const shapes = page.locator("g[data-id^='p-']");
  for (const name of ["Sportello", "Rinnovi"]) {
    await page.getByRole("textbox", { name: "Nome della proposta" }).fill(name);
    await page.getByRole("button", { name: "Inserisci forma" }).click();
  }
  await expect(shapes).toHaveCount(2);
  await scegli(page.getByRole("combobox", { name: "Da", exact: true }), "Sportello");
  await scegli(page.getByRole("combobox", { name: "A", exact: true }), "Rinnovi");
  await page.getByRole("textbox", { name: "Nome del flusso" }).fill("invio polizza");
  await page.getByRole("button", { name: "Aggiungi freccia" }).click();
  await page.getByRole("button", { name: "Salva", exact: true }).click();
  await expect(page.getByRole("button", { name: "Salvato", exact: true })).toBeVisible();
  await page.reload();
  await modes.getByRole("button", { name: "Confronta" }).click();
  await expect(shapes).toHaveCount(2);
  await expect(page.getByText(/→ invio polizza →/)).toBeVisible();
  await page.screenshot({ path: "test-results/schermate/arch-proposta/confronto-1440.png", fullPage: true });
  await modes.getByRole("button", { name: "Catalogo" }).click();
  await expect(shapes).toHaveCount(0);
  await modes.getByRole("button", { name: "Progetta" }).click();
  await expect(shapes).toHaveCount(2);
  await page.setViewportSize({ width: 375, height: 812 });
  await expectNoHorizontalScroll(page);
});
