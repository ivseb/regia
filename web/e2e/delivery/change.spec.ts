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
  await expect(sec.getByText("Non ancora autorizzato.")).toBeVisible();
  // Le verifiche compaiono solo in osservazione.
  await expect(sec.getByText("Le verifiche compaiono quando il change entra in osservazione.")).toBeVisible();
  await expect(sec.getByTestId("change-certification-link")).toBeVisible();
});

test("a 375 px: la scheda del change non scorre in orizzontale", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 800 });
  await login(page, "admin");
  const c = await call(page.request, "POST", "/api/v1/changes", { title: uniq("Change stretto"), class: "Standard" });
  await page.goto(`/e/${c.key}`);
  await expect(page.getByTestId("change-section")).toBeVisible();
  await expectNoHorizontalScroll(page);
});
