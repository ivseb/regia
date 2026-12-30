// Change di esercizio (docs/change.md): un change creato dall'API compare come elemento con la scheda «Change»,
// con l'autorizzazione e le verifiche dopo il rilascio, anche a 375 px. Le regole (autorizzazione, gate,
// consegna, riempimento dei change già presenti) le prova internal/itest/change_test.go.
import { test, expect } from "@playwright/test";
import { call, expectNoHorizontalScroll, login, uniq } from "../fixtures";

test("il change è un elemento: scheda Change, finestra e stato", async ({ page }) => {
  await login(page, "admin");
  const c = await call(page.request, "POST", "/api/v1/changes", {
    title: uniq("Nuovo calcolo del premio"),
    class: "Normale",
    window_start: "2026-12-12T22:00:00+01:00",
    window_end: "2026-12-13T02:00:00+01:00",
  });
  expect(c.key).toMatch(/^CHG-\d+$/);
  await page.goto(`/e/${c.key}`);
  const sec = page.getByTestId("change-section");
  await expect(sec).toBeVisible();
  await expect(sec.getByText(c.number, { exact: true })).toBeVisible();
  // L'autorizzazione che manca la dice la guida in testata, una volta sola.
  await expect(page.getByTestId("change-guide")).toContainText("Percorso previsto");
  await expect(sec.getByText("Autorizzazione", { exact: true })).toHaveCount(0);
  // Le verifiche compaiono solo in osservazione.
  await expect(sec.getByText("Verifiche dopo il rilascio")).toHaveCount(0);
  // Senza rilasci: solo «Pianifica il rilascio», niente frasi di vuoto e niente certificazione da aprire.
  await expect(sec.getByTestId("pianifica-dal-change")).toBeVisible();
  await expect(sec).not.toContainText("Nessun");
  await expect(sec.getByTestId("change-certification-link")).toHaveCount(0);
});

test("un change annullato non chiede più finestra, piano e verifiche", async ({ page }) => {
  await login(page, "admin");
  const c = await call(page.request, "POST", "/api/v1/changes", { title: uniq("Change annullato"), class: "Normale" });
  const { element } = await call(page.request, "GET", `/api/v1/elements/${c.key}`);
  await call(page.request, "POST", `/api/v1/elements/${element.id}/transitions`, {
    to: "Annullato",
    comment: "L'intervento non serve più",
  });
  await page.goto(`/e/${c.key}`);
  await expect(page.getByTestId("change-section")).toBeVisible();
  await expect(page.getByTestId("change-finestra-piano")).toHaveCount(0);
  await expect(page.getByTestId("change-checks")).toHaveCount(0);
  await expect(page.getByTestId("change-guide")).toContainText("Intervento concluso");
  await expect(page.getByTestId("change-guide")).not.toContainText("Da definire");
});

test("a 375 px: la scheda del change non scorre in orizzontale", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 800 });
  await login(page, "admin");
  const c = await call(page.request, "POST", "/api/v1/changes", { title: uniq("Change stretto"), class: "Standard" });
  await page.goto(`/e/${c.key}`);
  await expect(page.getByTestId("change-section")).toBeVisible();
  await expectNoHorizontalScroll(page);
});
