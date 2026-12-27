// L'elenco delle applicazioni e gli asset logici: filtri, gruppi, ricerca; di un asset che cosa lo compone e di che
// cosa ha bisogno. Le schermate vanno in test-results/schermate/catalog/.
import { test, expect, type Page } from "@playwright/test";
import { expectNoHorizontalScroll, login, scegli } from "../fixtures";
import { seedCatalog, type Seeded } from "./catalogSeed";

let org: Seeded;

async function photo(page: Page, name: string) {
  await page.screenshot({ path: `test-results/schermate/catalog/${name}-1400.png`, fullPage: true });
  await page.setViewportSize({ width: 375, height: 800 });
  await page.waitForTimeout(250);
  await page.screenshot({ path: `test-results/schermate/catalog/${name}-375.png`, fullPage: true });
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 1400, height: 900 });
}

test.describe("Elenco e asset logici", () => {
  test.describe.configure({ mode: "serial" });
  test.beforeAll(async ({ playwright, baseURL }) => {
    org = await seedCatalog(playwright, baseURL!, "catalog", "Org elenco");
  });
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1400, height: 900 });
    await login(page, "admin", org.tenant);
  });

  test("l'elenco dice che cosa fa ogni applicazione, si filtra, si raggruppa e si cerca", async ({ page }) => {
    await page.goto("/architecture?tab=applications");
    const table = page.getByTestId("catalog-table");
    const row = (name: string) => table.getByRole("row").filter({ has: page.getByRole("link", { name, exact: true }) });
    await expect(table.getByRole("row").nth(1)).toContainText("Gestore sinistri"); // la più importante per prima
    await expect(row("Gestore sinistri")).toContainText("Apre, segue e chiude le pratiche di sinistro");
    await expect(row("Gestore sinistri")).toContainText("Java 8");
    await expect(row("Gestore sinistri")).toContainText("3 altre");
    await expect(row("Archivio dei documenti")).toContainText("Nessuno ne risponde");
    await expect(row("Portale dei periti")).toContainText("Nessuna, per quanto si sa");
    await photo(page, "elenco");

    const filters = page.getByRole("group", { name: "Filtri" });
    await filters.getByRole("button", { name: "1 senza responsabile" }).click();
    await expect(table.getByRole("row")).toHaveCount(2);
    await expect(row("Archivio dei documenti")).toBeVisible();
    // Un filtro senza risultati non si offre.
    await expect(filters.getByRole("button", { name: /Internet/ })).toHaveCount(0);
    await filters.getByRole("button", { name: "6 applicazioni" }).click();

    await scegli(page.getByRole("combobox", { name: "Raggruppa per" }), "Asset logico");
    for (const name of ["Canali digitali", "Sinistri", "Non indicato"])
      await expect(table.getByRole("rowheader", { name: new RegExp("^" + name) })).toBeVisible();
    await expect(row("Archivio dei documenti")).toHaveCount(2); // in comune: sta in tutti e due
    await photo(page, "gruppi");

    await page.getByRole("textbox", { name: "Cerca" }).fill("java");
    await expect(row("Gestore sinistri")).toBeVisible();
    await expect(row("Portale web clienti")).toHaveCount(0);
  });

  test("un asset logico dice da che cosa è composto; un'applicazione si aggiunge e si toglie dalla sua pagina", async ({
    page,
  }) => {
    await page.goto("/architecture?tab=asset");
    const list = page.getByTestId("asset-list");
    const claims = list
      .getByRole("listitem")
      .filter({ has: page.getByRole("link", { name: "Sinistri", exact: true }) });
    await expect(claims).toContainText("3 applicazioni, 1 critica");
    await expect(claims).toContainText("Archivio dei documenti (in comune)");
    await expect(page.getByTestId("without-asset")).toContainText("Reportistica direzionale");
    await photo(page, "asset");

    await list.getByRole("link", { name: "Canali digitali", exact: true }).click();
    const box = page.getByTestId("asset-composition");
    await expect(box).toContainText("in comune con Sinistri");
    await expect(page.getByTestId("asset-needs")).toContainText("Gestore sinistri");
    await photo(page, "asset-pagina");

    await expect(page.getByTestId("asset-answers")).toContainText("Nessuno ne risponde");
    await page.getByTestId("asset-answers").getByRole("button", { name: "modifica" }).click();
    await scegli(box.getByRole("combobox", { name: "Chi risponde di Canali digitali" }), /^Canali/, {
      cerca: "Canali",
    });
    await expect(page.getByTestId("asset-answers")).toContainText("Ne risponde Canali");

    await box.getByRole("button", { name: "Aggiungi un'applicazione" }).click();
    await scegli(box.getByRole("combobox", { name: "Applicazione" }), /Reportistica/, { cerca: "Reportistica" });
    await box.getByRole("button", { name: "Collega", exact: true }).click();
    const added = box.getByRole("listitem").filter({ hasText: "Reportistica direzionale" });
    await expect(added).toBeVisible();
    await added.getByRole("button", { name: "Scollega" }).click();
    await expect(added).toHaveCount(0);
  });

  test("un asset nuovo si apre sulla sua pagina, dove si aggiungono le applicazioni", async ({ page }) => {
    await page.goto("/architecture?tab=asset");
    await page.getByRole("button", { name: "Nuovo asset logico" }).click();
    const form = page.getByRole("form", { name: "Nuovo asset logico" });
    await form.getByRole("textbox").first().fill("Area agenzie");
    await form.getByLabel("Che cos'è (facoltativo)").fill("Tutto quello che usano le agenzie.");
    // Qui non ci sono divisioni né reparti: non c'è un'unità da chiedere.
    await expect(form.getByTestId("owner-unit")).toHaveCount(0);
    await form.getByRole("button", { name: "Aggiungi" }).click();
    await expect(page.getByRole("heading", { level: 1 })).toContainText("Area agenzie");
    await expect(page.getByTestId("asset-composition")).toContainText("Ancora nessuna applicazione");
    await expect(page.getByTestId("descrizione-testo")).toContainText("Tutto quello che usano le agenzie.");
  });
});
