// La domanda «di quale unità è» nei moduli di rischi, incidenti, applicazioni e asset e nel dialogo «+ Crea».
import { expect, test, type Page } from "@playwright/test";
import { apiAs, call, login, scegli, uniq } from "../fixtures";

const shot = (page: Page, name: string) => page.screenshot({ path: test.info().outputPath(`${name}.png`) });

test("risk, incident, application, asset and the quick dialog ask which unit owns the item", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const name = uniq("Reparto perizie");
  await call(req, "POST", "/api/v1/org/units", { name, kind: "department" });
  await login(page, "admin");
  const choose = async (scope: ReturnType<Page["getByTestId"]>) =>
    scegli(scope.getByRole("combobox", { name: "Unità responsabile" }), new RegExp(name), { cerca: name });
  const owned = async (key: string) => {
    const sharing = await call<{ unit_name: string }>(req, "GET", `/api/v1/elements/${key}/sharing`);
    expect(sharing.unit_name, key).toBe(name);
  };
  const opened = async () => {
    await expect(page).toHaveURL(/\/e\/[^/]+/);
    await owned(page.url().split("/e/")[1].split(/[?#/]/)[0]);
  };
  const field = page.getByTestId("owner-unit");

  await page.goto("/risks?tab=risks");
  await page.getByRole("button", { name: /^Nuovo rischio/ }).click();
  await page.getByLabel("Rischio", { exact: true }).fill(uniq("Perizie in ritardo"));
  await choose(field);
  await shot(page, "risk");
  await page.getByRole("button", { name: "Crea il rischio" }).click();
  await opened();

  // Un incidente si registra subito: l'unità si può dire dopo.
  await page.goto("/risks?tab=incidents");
  await page.getByRole("button", { name: "Segnala un incidente" }).click();
  await scegli(field.getByRole("combobox", { name: "Unità responsabile" }), "Da indicare dopo");
  await shot(page, "incident");
  const incident = uniq("Portale periti fermo");
  await page.getByLabel("Cosa succede").fill(incident);
  await page.locator("form").filter({ has: field }).locator("button.btn-primary").click();
  await expect
    .poll(async () => {
      const { items } = await call<{ items: { title: string }[] }>(req, "GET", "/api/v1/incidents");
      return items.some((x) => x.title === incident);
    })
    .toBe(true);

  await page.goto("/architecture?tab=applications");
  await page.getByRole("button", { name: /^Nuova applicazione/ }).click();
  const app = uniq("Perizie");
  await page.getByLabel("Nome", { exact: true }).fill(app);
  await choose(field);
  await shot(page, "application");
  await page.getByRole("button", { name: "Crea", exact: true }).click();
  // Resta nell'elenco, dove se ne aggiungono altre.
  await expect(page.getByRole("link", { name: app })).toBeVisible();
  const { items } = await call<{ items: { key: string; name: string }[] }>(
    req,
    "GET",
    "/api/v1/architecture/applications",
  );
  await owned(items.find((x) => x.name === app)!.key);

  await page.goto("/architecture?tab=asset");
  await page.getByRole("button", { name: "Nuovo asset logico" }).click();
  const asset = page.getByRole("form", { name: "Nuovo asset logico" });
  await asset.getByRole("textbox").first().fill(uniq("Area periti"));
  await choose(field);
  await shot(page, "asset");
  await asset.getByRole("button", { name: "Aggiungi" }).click();
  await opened();

  await page.goto("/requests");
  await page
    .getByRole("button", { name: /^\+ Crea/ })
    .first()
    .click();
  const dialog = page.getByRole("dialog", { name: "Crea" });
  await dialog.getByLabel("Titolo").fill(uniq("Perizia in video"));
  await choose(dialog.getByTestId("owner-unit"));
  await shot(page, "quick");
  await dialog.getByRole("button", { name: "Crea", exact: true }).click();
  await opened();
  await req.dispose();
});
