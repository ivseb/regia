// La pagina di un'applicazione: la scheda nell'ordine in cui la si vuole conoscere, le voci che si cambiano dove si
// leggono, i collegamenti nei due versi e le altre schede. Le schermate vanno in test-results/schermate/application/.
import { test, expect, type Page } from "@playwright/test";
import { expectNoHorizontalScroll, login, scegli } from "../fixtures";
import { seedCatalog, type Seeded } from "./catalogSeed";

let org: Seeded;

async function photo(page: Page, name: string) {
  await page.screenshot({ path: `test-results/schermate/application/${name}-1400.png`, fullPage: true });
  await page.setViewportSize({ width: 375, height: 800 });
  await page.waitForTimeout(250);
  await page.screenshot({ path: `test-results/schermate/application/${name}-375.png`, fullPage: true });
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 1400, height: 900 });
}

const facts = (page: Page) => page.getByTestId("application-facts");
const fact = (page: Page, id: string) => facts(page).locator(`[data-fact="${id}"]`);

test.describe("Pagina dell'applicazione", () => {
  test.describe.configure({ mode: "serial" });
  test.beforeAll(async ({ playwright, baseURL }) => {
    org = await seedCatalog(playwright, baseURL!, "apppage", "Org applicazione");
  });
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1400, height: 900 });
    await login(page, "admin", org.tenant);
  });

  test("la scheda dice che cosa fa, con che tecnologie gira e con chi parla", async ({ page }) => {
    await page.goto(`/e/${org.keys.GS}`);
    const card = page.getByRole("tabpanel", { name: "Scheda" });
    await expect(card.getByText("Apre, segue e chiude le pratiche di sinistro")).toBeVisible();
    await expect(page.getByTestId("application-tech")).toContainText("Java 8");
    await expect(page.getByTestId("application-tech")).toContainText("supporto finito");
    const talks = page.getByTestId("application-talks");
    for (const name of ["Portale web clienti", "Reportistica direzionale", "Archivio dei documenti"])
      await expect(talks.getByRole("link", { name, exact: true })).toBeVisible();
    await expect(talks.getByRole("listitem").first()).toContainText(
      "chiama le API di · criticità media · dati personali",
    );
    await expect(fact(page, "assets")).toContainText("Sinistri");
    await photo(page, "scheda");

    await talks.getByRole("link", { name: "Che cosa succede se si ferma?" }).click();
    await expect(page).toHaveURL(new RegExp(`/architecture/map\\?.*node=${org.keys.GS}`));
    // La mappa si apre già sugli effetti del fermo: il pulsante li spegne.
    await expect(page.getByRole("button", { name: "Basta, torna alla mappa" })).toHaveAttribute("aria-pressed", "true");
  });

  test("ogni voce si cambia dove si legge e resta dopo aver ricaricato", async ({ page }) => {
    await page.goto(`/e/${org.keys.WEB}`);
    await fact(page, "criticality").getByRole("button", { name: "Cambia: Criticità" }).click();
    await photo(page, "cambia");
    await scegli(fact(page, "criticality").getByRole("combobox", { name: "Criticità" }), "critica");
    await fact(page, "criticality").getByRole("button", { name: "Salva" }).click();
    await expect(fact(page, "criticality").getByRole("button", { name: "Salva" })).toHaveCount(0);
    await expect(fact(page, "criticality")).toContainText("critica");

    // Una voce sola aperta per volta.
    await fact(page, "rto")
      .getByRole("button", { name: /^Cambia/ })
      .click();
    await fact(page, "hosting")
      .getByRole("button", { name: /^Cambia/ })
      .click();
    await expect(facts(page).getByRole("button", { name: "Salva" })).toHaveCount(1);
    await fact(page, "hosting").getByRole("combobox", { name: "Dove gira" }).fill("on-premise");
    await fact(page, "hosting").getByRole("button", { name: "Salva" }).click();
    await expect(fact(page, "hosting")).toContainText("on-premise");

    await fact(page, "time")
      .getByRole("button", { name: /^Cambia/ })
      .click();
    await scegli(fact(page, "time").getByRole("combobox"), "investire");
    await fact(page, "time").getByRole("textbox", { name: "Perché" }).fill("È la porta dei clienti");
    await fact(page, "time").getByRole("button", { name: "Salva" }).click();
    await expect(fact(page, "time")).toContainText("È la porta dei clienti");

    await fact(page, "assets")
      .getByRole("button", { name: /^Cambia/ })
      .click();
    await scegli(fact(page, "assets").getByRole("combobox"), "Sinistri");
    await expect(fact(page, "assets").getByRole("button", { name: "Togli Sinistri" })).toBeVisible();

    await page.reload();
    await expect(fact(page, "criticality")).toContainText("critica");
    await expect(fact(page, "hosting")).toContainText("on-premise");
    await expect(fact(page, "time")).toContainText("investire");
    await expect(fact(page, "assets")).toContainText("Canali digitali, Sinistri");
  });

  test("un'ancora della continuità apre la voce giusta, e ?tab=details resta buono", async ({ page }) => {
    await page.goto(`/e/${org.keys.DOC}?tab=details#modifica-rto`);
    await expect(fact(page, "rto").getByRole("button", { name: "Salva" })).toBeVisible();
    await fact(page, "rto").getByRole("textbox").fill("4");
    await scegli(fact(page, "rto").getByRole("combobox"), "ore");
    await fact(page, "rto").getByRole("button", { name: "Salva" }).click();
    await expect(fact(page, "rto")).toContainText("4 h");
    await expect(page).not.toHaveURL(/#/);
  });

  test("le altre schede: lavori, codice e rilasci, sicurezza e continuità", async ({ page }) => {
    await page.goto(`/e/${org.keys.DWH}?tab=projects`);
    await expect(page.getByText("Nessun lavoro tocca questa applicazione adesso.")).toBeVisible();
    await page.getByRole("tab", { name: "Codice e rilasci" }).click();
    await expect(page.getByTestId("contesto-applicazione")).toBeVisible();
    await photo(page, "codice");
    await page.getByRole("tab", { name: "Sicurezza e continuità" }).click();
    await expect(page.getByRole("tabpanel", { name: "Sicurezza e continuità" })).toBeVisible();
    await photo(page, "sicurezza");
    await page.goto(`/e/${org.keys.APP}`);
    await expect(page.getByTestId("application-talks")).toContainText("Nessuno, per quanto si sa.");
  });
});
