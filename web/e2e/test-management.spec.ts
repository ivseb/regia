// Gestione dei test (docs/sviluppo/test-management.md): piano dei test con cartelle, nuovo caso
// dalla pagina, passi scritti e salvati in una versione nuova, copertura sulla story, anche a
// 375 px. I dati di partenza li crea scripts/dev-demo-test.sh; le regole (versioni, conflitti,
// cartelle, permessi) le prova internal/itest/test_management_test.go.
import { test, expect } from "@playwright/test";
import { call, expectNoHorizontalScroll, login, uniq } from "./fixtures";

test("piano dei test: cartelle e casi dei dati di esempio", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/test");
  await expect(page.getByRole("heading", { name: "Piano dei test" }).first()).toBeVisible();
  const tree = page.getByRole("complementary", { name: "Cartelle" });
  await tree.getByRole("button", { name: /^Accesso/ }).click();
  const cases = page.getByRole("region", { name: "Casi di test" });
  await expect(cases.getByText("Accesso con SPID all'area riservata")).toBeVisible();
  await expect(cases.getByText("Download del contratto firmato in PDF")).toHaveCount(0);
  // La cartella madre conta anche le sottocartelle.
  await tree.getByRole("button", { name: /^Area riservata/ }).click();
  await expect(cases.getByText("Download del contratto firmato in PDF")).toBeVisible();
});

test("nuovo caso, passi salvati in una versione nuova, copertura sulla story", async ({ page }) => {
  await login(page, "admin");
  const title = uniq("Bonifico verso IBAN estero");
  await page.goto("/test");
  await page.getByRole("button", { name: "Nuovo caso" }).click();
  const dlg = page.getByRole("dialog");
  await dlg.getByLabel("Titolo").fill(title);
  await dlg.getByRole("button", { name: "Crea e scrivi i passi" }).click();
  await expect(page).toHaveURL(/\/e\/WEB-\d+/);
  const key = page.url().split("/e/")[1].split(/[?#]/)[0];
  const steps = page.getByRole("form", { name: "Passi" });
  await expect(steps).toBeVisible();
  await steps.getByLabel("Precondizioni").fill("Cliente con conto attivo");
  await steps.getByLabel("Azione").first().fill("Apri la pagina dei bonifici");
  await steps.getByLabel("Risultato atteso").first().fill("Compare il modulo");
  await steps.getByRole("button", { name: "Aggiungi un passo" }).click();
  await steps.getByLabel("Azione").nth(1).fill("Inserisci un IBAN tedesco");
  await steps.getByLabel("Risultato atteso").nth(1).fill("Il bonifico è accettato");
  await steps.getByRole("button", { name: "Salva i passi" }).click();
  await expect.poll(async () => (await call(page.request, "GET", `/api/v1/testing/cases/${key}`)).steps_version, { timeout: 15000 }).toBe(2);
  const c = await call(page.request, "GET", `/api/v1/testing/cases/${key}`);
  expect(c.step_list).toHaveLength(2);
  expect(c.preconditions).toBe("Cliente con conto attivo");

  // Collegato a una story, il caso compare nella sua scheda «Test».
  const story = await call(page.request, "POST", "/api/v1/work/spaces/WEB/items", { type: "story", title: uniq("Bonifici esteri") });
  await call(page.request, "POST", `/api/v1/testing/cases/${key}/verifies`, { target: story.key });
  await page.goto(`/e/${story.key}`);
  await page.getByRole("tab", { name: "Test" }).or(page.getByRole("button", { name: "Test", exact: true })).first().click();
  await expect(page.getByRole("region", { name: "Test" }).getByText(title)).toBeVisible();
});

test("a 375 px: piano dei test e pagina del caso senza scorrimento orizzontale", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 800 });
  await login(page, "admin");
  await page.goto("/test");
  await expect(page.getByRole("region", { name: "Casi di test" })).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expectNoHorizontalScroll(page);
  const plan = await call(page.request, "GET", "/api/v1/testing/plan?space=WEB");
  await page.goto(`/e/${plan.items[0].key}`);
  await expect(page.getByRole("region", { name: "Passi" }).or(page.getByRole("form", { name: "Passi" })).first()).toBeVisible();
  await expectNoHorizontalScroll(page);
});
