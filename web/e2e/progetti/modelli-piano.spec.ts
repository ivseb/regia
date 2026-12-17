// Modelli di piano: i modelli di sistema si duplicano (non si ribattono le fasi), la chiave si ricava dal nome
// e ogni fase di sistema ha la sua riga di spiegazione; anche a 375 px senza scorrimento orizzontale.
import { expect, test } from "@playwright/test";
import { expectNoHorizontalScroll, login, uniq } from "../fixtures";

test("si duplica un modello di sistema: la chiave nasce dal nome e le fasi sono già quelle", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/configurazione/modelli-di-piano");
  const mod = page.getByTestId("pianodoc-modelli");

  // Una riga di spiegazione per ogni fase di un modello di sistema.
  const cascata = mod.getByRole("listitem").filter({ hasText: "A cascata" });
  await cascata.getByText("Cosa si fa in ogni fase").click();
  await expect(cascata).toContainText("Si progetta la soluzione prima di costruirla.");

  const nome = uniq("Cascata nostra");
  await mod.getByRole("button", { name: "Duplica: A cascata" }).click();
  const form = mod.getByRole("form", { name: "Modello di piano" });
  await expect(form.getByLabel("Nome della fase 1")).toHaveValue("Analisi");
  await expect(form.getByLabel("Nome della fase 6")).toHaveValue("Rilascio");
  await form.getByLabel("Nome", { exact: true }).fill(nome);
  // La chiave si compila da sola, senza accenti né spazi.
  await expect(form.getByLabel("Chiave")).toHaveValue(/^cascata_nostra_/);
  await expect(form.getByText("«Realizzazione» segna la fase in cui si costruisce")).toBeVisible();
  await expectNoHorizontalScroll(page);
  await form.getByRole("button", { name: "Salva" }).click();
  await expect(mod.getByText(nome)).toBeVisible();

  await page.setViewportSize({ width: 375, height: 812 });
  await page.reload();
  await expectNoHorizontalScroll(page);
});
