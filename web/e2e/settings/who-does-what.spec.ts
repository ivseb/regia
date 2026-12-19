// «Chi fa cosa» (docs/who-does-what.md): l'amministratore vede, per i moduli accesi, chi fa ogni azione;
// chi non può fare un'azione legge chi la fa e a chi chiedere il ruolo; la conformità vede le campagne di
// revisione degli accessi; «/continuity» porta alla scheda vera. Sola lettura: non cambia dati.
import { test, expect } from "@playwright/test";
import { expectNoHorizontalScroll, login } from "../fixtures";

test("chi fa cosa: copertura per l'amministratore, anche a 375 px", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/settings/people?tab=duties");
  const pagina = page.getByTestId("chi-fa-cosa");
  await expect(pagina).toBeVisible();
  await expect(
    page.getByRole("navigation", { name: "Ruoli" }).getByRole("link", { name: "Chi fa cosa" }),
  ).toHaveAttribute("aria-current", "page");
  // Nei dati di esempio chi crea gli elementi c'è, e lo dice con i nomi.
  const scrivere = page.getByTestId("compito-element_write");
  await expect(scrivere).toHaveAttribute("data-gap", "false");
  await expect(scrivere).toContainText("Anna Moretti");
  // La conformità valida le evidenze; il ruolo si legge accanto.
  await expect(page.getByTestId("compito-grc_admin")).toContainText("Compliance officer");
  await expect(page.getByTestId("chi-fa-cosa-stato")).toBeVisible();
  const persona = pagina.getByRole("searchbox", { name: "Nome della persona" });
  await persona.fill("moretti");
  await expect(scrivere).toBeVisible();
  await persona.fill("nessuna-persona-possibile");
  await expect(scrivere).toHaveCount(0);
  await pagina.getByRole("checkbox", { name: "Solo compiti bloccanti scoperti" }).check();
  await expect(persona).toBeDisabled();
  await expect(pagina.locator('[data-gap="false"]')).toHaveCount(0);
  await pagina.getByRole("button", { name: "Azzera filtri" }).click();
  await expect(scrivere).toBeVisible();
  await page.setViewportSize({ width: 375, height: 800 });
  await expectNoHorizontalScroll(page);
});

test("chi non lancia le revisioni degli accessi legge chi lo fa; la conformità vede le campagne", async ({ page }) => {
  await login(page, "conformita");
  await page.goto("/settings/access-reviews");
  const nota = page.getByTestId("chi-puo-access.review");
  await expect(nota).toContainText("Responsabile degli accessi");
  await expect(nota).toContainText("Matteo Ferrara");
  await expect(page.getByRole("button", { name: "Nuova campagna" })).toHaveCount(0);
  await expect(page.getByText("Nessuna campagna con voci da rivedere per te")).toHaveCount(0);
});

test("«/continuity» porta alla scheda della continuità", async ({ page }) => {
  await login(page, "rischi");
  await page.goto("/continuity");
  await expect(page).toHaveURL(/\/architecture\/continuity/);
});
