import { expect, test } from "@playwright/test";
import { call, expectNoHorizontalScroll, login, uniq } from "../fixtures";

test("dal rilascio al collaudo, varianti e copertura esplicita", async ({ page }) => {
  await login(page, "admin");
  const apps = await call(page.request, "GET", "/api/v1/architecture/applications");
  const app = apps.items[0];
  const version = "9.81.0";
  const change = "CHG-4811";
  await page.goto(
    `/test/cycles?stato=all&app=` + app.id + `&versione=` + version + `&change=` + change + "&tipo=accettazione",
  );
  await expect(page.getByTestId("release-test-scope")).toContainText(change);
  await page.getByRole("button", { name: "Nuovo ciclo", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByLabel("Versione", { exact: true })).toHaveValue(version);
  await expect(dialog.getByLabel("Numero di change", { exact: true })).toHaveValue(change);
  await expect(dialog.getByText(app.name, { exact: true }).first()).toBeVisible();

  await page.goto(
    "/test/cycles?stato=all&app=" + app.key + "&versione=" + version + "&change=" + change + "&tipo=accettazione",
  );
  await page.getByRole("button", { name: "Nuovo ciclo", exact: true }).click();
  await expect(dialog.getByText(app.name, { exact: true }).first()).toBeVisible();

  const c = await call(page.request, "POST", "/api/v1/testing/cases", {
    space: "WEB",
    title: uniq("Profilo"),
    steps: [{ action: "Apri {{canale}}", expected: "Profilo {{ruolo}}" }],
  });
  const cy = await call(page.request, "POST", "/api/v1/testing/cycles", {
    name: uniq("Varianti"),
    application: app.id,
    version,
    change_number: change,
    kind: "accettazione",
  });
  await call(page.request, "POST", `/api/v1/testing/cycles/` + cy.id + "/items", {
    cases: [c.key],
    variants: [
      "ruolo=cliente, canale=app",
      "ruolo=agente, canale=app",
      "ruolo=cliente, canale=web",
      "ruolo=agente, canale=web",
    ],
  });
  await page.setViewportSize({ width: 375, height: 824 });
  await page.goto(`/test/cycles/` + cy.id);
  const items = page.getByRole("region", { name: "Casi pianificati" });
  await expect(items.getByText(/canale=(app|web), ruolo=/)).toHaveCount(4);
  await expect(page.getByText(/Perimetro da definire/).first()).toBeVisible();
  await expect(page.getByTestId("revisioni-collaudo")).toContainText(/bozza/i);
  await expectNoHorizontalScroll(page);
  await items.getByRole("button", { name: "Esegui" }).first().click();
  await expect(page.getByText("Apri app", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("Profilo cliente", { exact: true }).first()).toBeVisible();
  await expectNoHorizontalScroll(page);
});

test("la simulazione della soglia mostra le pratiche prima del salvataggio", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/risks?tab=configurazione");
  const matrix = page.getByRole("region", { name: /^Matrice / }).first();
  await matrix.getByRole("button", { name: "Modifica", exact: true }).click();
  const field = matrix.getByLabel("Soglia di attenzione");
  await field.fill((await field.inputValue()) === "1" ? "2" : "1");
  const preview = matrix.getByTestId("anteprima-soglia");
  await expect(preview).toContainText(/Rischi oltre soglia/);
  await expect(preview).toContainText(/sui [1-9]\d* rischi aperti/);
  await page.setViewportSize({ width: 375, height: 824 });
  await expectNoHorizontalScroll(page);
});

test("lavorazione, versioni e decisioni conservano il contesto", async ({ page }) => {
  await login(page, "admin", "esempio");
  await page.goto("/devsecops/vulnerabilities");
  const views = page.getByTestId("viste-interventi");
  for (const name of ["Decisioni registrate", "In attesa di rilascio", "Tutti gli interventi"]) {
    const view = views.getByRole("button", { name, exact: true });
    await view.click();
    await expect(view).toHaveAttribute("aria-pressed", "true");
  }
  await views.getByRole("link", { name: "Confronta gli ambienti" }).click();
  await expect(page.getByTestId("matrice-ambienti")).toBeVisible();
});
