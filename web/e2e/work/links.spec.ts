// Collegamenti dalla scheda: da una story senza collegamenti si aggiunge «collegato a» e lo si toglie,
// e si cambia l'epic a cui appartiene. In un'organizzazione creata apposta. Anche a 375 px.
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login, networkStalled, scegli } from "../fixtures";

let TENANT = "";
let STORY = "";
let ALTRA = "";
let EPIC_A = "";
let EPIC_B = "";

test.describe("Collegamenti dalla scheda", () => {
  test.describe.configure({ mode: "serial" });

  test.beforeAll(async ({ playwright, baseURL }) => {
    const { req: platform } = await apiAs(playwright, baseURL!, "admin");
    const slug = `coll-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
    await createTenant(platform, "Org collegamenti " + slug, slug);
    await platform.dispose();
    TENANT = slug;
    const { req } = await apiAs(playwright, baseURL!, "admin", slug);
    await call(req, "POST", "/api/v1/teams", { name: "Web" });
    const item = (type: string, title: string, parent?: string) =>
      call<{ key: string }>(req, "POST", "/api/v1/work/spaces/WEB/items", {
        type,
        title,
        ...(parent ? { parent } : {}),
      });
    EPIC_A = (await item("epic", "Ordini online")).key;
    EPIC_B = (await item("epic", "Fatturazione")).key;
    STORY = (await item("story", "Nuovo ordine", EPIC_A)).key;
    ALTRA = (await item("story", "Storico ordini", EPIC_A)).key;
    await req.dispose();
  });

  // La sezione può essere chiusa: la si apre dal titolo, come fa chi la usa.
  async function apri(page: Page) {
    const sezione = page
      .locator("details")
      .filter({ has: page.locator("summary", { hasText: /Collegamenti/ }) })
      .first();
    await expect(sezione).toBeVisible();
    await networkStalled(page, 3000);
    if (!(await sezione.evaluate((d) => (d as HTMLDetailsElement).open))) await sezione.locator("summary").click();
    return sezione;
  }

  test("si aggiunge «collegato a» e si toglie", async ({ page }) => {
    await login(page, "admin", TENANT);
    await page.goto(`/e/${STORY}`);
    let sezione = await apri(page);
    await sezione.getByRole("button", { name: "Aggiungi" }).click();
    await scegli(sezione.getByRole("combobox").first(), /collegato a/);
    await scegli(sezione.getByRole("combobox").nth(1), new RegExp(ALTRA), { cerca: "Storico" });
    await sezione.getByRole("button", { name: "Collega" }).click();
    await expect(sezione.getByRole("link", { name: new RegExp(ALTRA) })).toBeVisible();
    // Sull'altra scheda c'è lo stesso collegamento.
    await page.goto(`/e/${ALTRA}`);
    sezione = await apri(page);
    await expect(sezione.getByRole("link", { name: new RegExp(STORY) })).toBeVisible();
    await page.goto(`/e/${STORY}`);
    sezione = await apri(page);
    await page.getByRole("button", { name: `Togli il collegamento con ${ALTRA}` }).click();
    await expect(sezione.getByRole("link", { name: new RegExp(ALTRA) })).toHaveCount(0);
    await expect(sezione.getByRole("button", { name: "Aggiungi" })).toBeVisible();
  });

  test("si cambia l'epic", async ({ page }) => {
    await login(page, "admin", TENANT);
    await page.goto(`/e/${STORY}`);
    const epica = page.getByRole("combobox", { name: "Epica" });
    await expect(epica).toBeVisible();
    await scegli(epica, new RegExp(EPIC_B), { cerca: "Fattur" });
    await expect(epica).toContainText(EPIC_B);
    await page.reload();
    await expect(page.getByRole("combobox", { name: "Epica" })).toContainText(EPIC_B);
  });

  test("sul telefono la sezione si usa senza scorrere di lato", async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 });
    await login(page, "admin", TENANT);
    await page.goto(`/e/${STORY}`);
    const sezione = await apri(page);
    await expect(sezione.getByRole("button", { name: "Aggiungi" })).toBeVisible();
    await expectNoHorizontalScroll(page);
  });
});
