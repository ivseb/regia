// Architettura: una mappa o un elenco vuoti dicono che sono i filtri, e si torna indietro da lì.
import { expect, test } from "@playwright/test";
import { apiAs, call, login, scegli } from "../fixtures";
import { seedCatalog, type Seeded } from "./catalogSeed";

test.describe.configure({ mode: "serial" });
let s: Seeded;
test.beforeAll(async ({ playwright, baseURL }) => {
  s = await seedCatalog(playwright, baseURL!, "ea-filters", "Filtri");
});

test("a map left empty by the filters says so and gives them back", async ({ page }) => {
  await login(page, "admin", s.tenant);
  await page.goto("/architecture");
  await expect(page.getByTestId("map-card").first()).toBeVisible();
  const filters = page.getByTestId("map-filters");
  await filters.locator("summary").click();
  // «Dati» ha solo un'applicazione di criticità bassa.
  await scegli(filters.getByText("Team", { exact: true }).locator("..").getByRole("combobox"), "Dati");
  await scegli(filters.getByText("Criticità", { exact: true }).locator("..").getByRole("combobox"), { value: "4" });
  const none = page.getByTestId("map-none-shown");
  await expect(none).toContainText("Nessuna applicazione con questi filtri.");
  await none.getByRole("button", { name: "Togli i filtri" }).click();
  await expect(none).toHaveCount(0);
  await expect(page.getByTestId("map-card").first()).toBeVisible();
});

test("a diagram never goes back to all the links when the last one is turned off", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin", s.tenant);
  const d = await call<{ id: string }>(req, "POST", "/api/v1/architecture/diagrams", { name: "Collegamenti" });
  await req.dispose();
  await login(page, "admin", s.tenant);
  await page.goto(`/architecture/diagrams/${d.id}`);
  const links = page.getByRole("group", { name: "Collegamenti da mostrare" });
  await expect(links).toBeVisible();
  const boxes = links.getByRole("checkbox");
  const count = await boxes.count();
  // La prima casella è «tutti»: le altre si spengono una alla volta, tranne l'ultima.
  for (let i = 1; i < count - 1; i++) await boxes.nth(i).uncheck();
  await expect(boxes.first()).not.toBeChecked();
  await expect(boxes.nth(count - 1)).toBeChecked();
  await expect(boxes.nth(count - 1)).toBeDisabled();
});

test("the table of what to do with each application says when the rating filter empties it", async ({ page }) => {
  await login(page, "admin", s.tenant);
  await page.goto("/architecture/rationalization");
  const table = page.locator("#valutazione-time");
  await expect(table.getByRole("row")).not.toHaveCount(1);
  await scegli(table.getByRole("combobox", { name: "Filtra per valutazione" }), { index: 1 });
  await expect(table).toContainText("Nessun risultato. Prova a cambiare i filtri.");
  await scegli(table.getByRole("combobox", { name: "Filtra per valutazione" }), { value: "none" });
  await expect(table).not.toContainText("Nessun risultato");
});

test("the catalogue checks say when the search finds nothing", async ({ page }) => {
  await login(page, "admin", s.tenant);
  await page.goto("/architecture?tab=applications");
  await page.getByRole("button", { name: "Controlla i dati del catalogo" }).click();
  await page.getByRole("textbox", { name: "Cerca sistema o team" }).fill("zzz");
  await expect(
    page.getByRole("status").filter({ hasText: "Nessun risultato. Prova a cambiare i filtri." }),
  ).toBeVisible();
});
