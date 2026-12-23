import { axeSevere } from "../sdlc-regulated-helpers";
import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { call, createTenant, login } from "../fixtures";

test.use({ bypassCSP: true });

async function setup(page: Page) {
  const slug = "racconto-" + randomUUID().slice(0, 10);
  await login(page, "admin");
  await createTenant(page.request, slug, slug);
  const me = await login(page, "admin", slug);
  const tenant = me.active_tenant!.tenant_id;
  const api = page.request;
  await call(api, "PUT", "/api/v1/tenant/guided-drafts", { tenant, enabled: true });
  const provider = await call(api, "POST", "/api/v1/ai/providers", { kind: "fake", name: "Prova" });
  await call(api, "PUT", "/api/v1/ai/settings", {
    enabled: true,
    deep: { provider_id: provider.id, model: "fake-deep" },
  });
  return tenant;
}
async function shot(page: Page, name: string, width = 1440) {
  await page.setViewportSize({ width, height: 960 });
  const desk = page.getByTestId("guided-desk");
  expect(await desk.evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThan(2);
  // Le risposte pronte le scrive il modello: anche una lunga resta dentro il suo pulsante.
  const cut = await desk
    .locator(".btn")
    .evaluateAll((all) => all.filter((b) => b.scrollWidth > b.clientWidth + 1).length);
  expect(cut).toBe(0);
  await page.screenshot({ path: test.info().outputPath(name + ".png"), animations: "disabled" });
}

test("Racconto · dal portale una domanda alla volta, fino al modulo già compilato", async ({ page }) => {
  const tenant = await setup(page);
  await call(page.request, "POST", "/api/v1/org-units", { name: "Ufficio sinistri", kind: "division" });
  await call(page.request, "POST", "/api/v1/demand/requests", {
    title: "Avvisare i clienti quando arrivano i documenti del sinistro",
    description: "Un'altra persona ha già chiesto la stessa cosa",
  });
  await page.goto("/portal");
  await page.getByTestId("guide-open").click();
  const desk = page.getByTestId("guided-desk");
  const start = desk.getByTestId("talk-start");
  await desk.getByTestId("talk-idea").fill("I clienti ci chiamano di continuo per i documenti.");
  await expect(start).toBeDisabled();
  await desk.getByTestId("talk-file").setInputFiles({
    name: "mail.txt",
    mimeType: "text/plain",
    buffer: Buffer.from("Da: agenzia\nI clienti telefonano ogni giorno."),
  });
  await expect(desk).toContainText("mail.txt");
  await desk.getByTestId("talk-consent").check();
  await shot(page, "partenza");
  expect(await axeSevere(page)).toEqual([]);
  await start.click();

  const question = desk.getByTestId("talk-question");
  const sheet = desk.getByTestId("guide-preview");
  await expect(question).toHaveText("Quante telefonate sono, più o meno?");
  await expect(sheet).toContainText("Dal file mail.txt");
  await expect(sheet).toContainText("Ci arriviamo tra poco");
  await expect(desk.getByRole("region", { name: "Richieste simili già aperte" })).toContainText(
    "documenti del sinistro",
  );
  await expect(desk.getByTestId("talk-consent")).toHaveCount(0);
  await shot(page, "domanda");
  await shot(page, "telefono", 375);
  expect(await axeSevere(page)).toEqual([]);
  await page.setViewportSize({ width: 1440, height: 960 });

  await desk.getByTestId("talk-unknown").click();
  await expect(desk.getByTestId("talk-ask")).toContainText("quante telefonate al giorno");
  await expect(question).toHaveText("Entro quando ti serve?");

  // Una correzione a mano non cancella ciò che si stava scrivendo, e resta anche dopo la risposta successiva.
  await desk.getByTestId("talk-answer").fill("Prima dell’autunno");
  await sheet.getByRole("button", { name: /Risultato/ }).click();
  await desk.getByTestId("guide-answer").fill("Un messaggio, senza telefonare.");
  await desk.getByTestId("guide-save").click();
  await expect(desk.getByTestId("talk-answer")).toHaveValue("Prima dell’autunno");
  await desk.getByTestId("talk-send").click();
  await expect(question).toHaveText("Per me basta così");
  await expect(sheet).toContainText("Un messaggio, senza telefonare.");

  await page.reload();
  await page.getByTestId("guide-open").click();
  await desk.locator(".gd-resume").click();
  await expect(question).toHaveText("Per me basta così");
  await shot(page, "fine");
  // L'elenco delle bozze arriva dopo il modulo: la persona non deve trovarlo vuoto.
  await page.route("**/api/v1/portal", async (r) => {
    await new Promise((done) => setTimeout(done, 1500));
    await r.continue();
  });
  await desk.getByRole("button", { name: /Vai all’invio/ }).click();
  await expect(page).toHaveURL(/\/portal\/new\?/);
  await expect(page.getByRole("heading", { name: "Controlla e invia", level: 2 })).toBeVisible();
  await expect(page.locator("main")).toContainText("Avvisare i clienti quando arrivano i documenti");
  await page.screenshot({ path: test.info().outputPath("modulo.png"), animations: "disabled" });
  const guides = (await call(page.request, "GET", "/api/v1/demand/guides")).items;
  expect(guides).toHaveLength(1);
  expect(tenant).toBeTruthy();
});

test("Racconto · se l’AI non risponde il testo resta e si finisce a mano o riprovando", async ({ page }) => {
  await setup(page);
  const open = await call(page.request, "POST", "/api/v1/demand/requests", {
    title: "Avvisare i clienti quando arrivano i documenti del sinistro",
    description: "Un'altra persona ha già chiesto la stessa cosa",
  });
  let down = true;
  await page.route("**/api/v1/demand/guides/*/talk", (r) =>
    down ? r.fulfill({ status: 503, json: { code: "ai.provider_down", status: 503, detail: "spento" } }) : r.continue(),
  );
  await page.goto("/requests/new");
  await page.getByTestId("guide-open").click();
  const desk = page.getByTestId("guided-desk");
  await desk.getByTestId("talk-idea").fill("Serve un avviso ai clienti");
  await desk.getByTestId("talk-consent").check();
  await desk.getByTestId("talk-start").click();
  await expect(desk.getByRole("alert")).toBeVisible();
  await expect(desk.getByTestId("talk")).toContainText("Serve un avviso ai clienti");
  await shot(page, "spento");
  await desk.getByText("Preferisco scrivere da me").click();
  await expect(desk.getByTestId("guide-question")).toBeVisible();
  await desk.getByTestId("talk-help").getByRole("button").click();
  down = false;
  await desk.getByTestId("talk-send").click();
  await expect(desk.getByTestId("talk-question")).toHaveText("Quante telefonate sono, più o meno?");
  const alike = desk.getByRole("region", { name: "Richieste simili già aperte" });
  await expect(alike.getByRole("link")).toHaveAttribute("href", "/e/" + open.key);
  await shot(page, "simili");
  await alike.getByRole("button", { name: /è diversa/ }).click();
  await expect(alike).toHaveCount(0);
  await desk.getByTestId("talk-choices").getByRole("button", { name: "Decine al giorno", exact: true }).click();
  await expect(desk.getByTestId("guide-preview")).toContainText("Decine al giorno");
  await desk.getByText("Basta così, vai all’invio").click();
  await desk.getByText("Conferma e crea").click();
  await expect(desk.getByRole("link", { name: /Apri DEM-/ })).toBeVisible();
});

test("Richieste simili · chi usa solo il portale sa che ne esiste una, non quale", async ({ page }) => {
  await setup(page);
  const api = page.request;
  const roles = await call(api, "GET", "/api/v1/admin/roles");
  const { member_id } = await call(api, "POST", "/api/v1/admin/members", {
    email: "business-" + randomUUID().slice(0, 8) + "@demo.test",
    display_name: "Elisa Bianchi",
    mode: "create",
    member_type: "requester",
    role_ids: [roles.items.find((r: { key: string }) => r.key === "requester").id],
  });
  const open = await call(api, "POST", "/api/v1/demand/requests", { title: "Portale sinistri per i clienti auto" });
  await call(api, "POST", "/api/v1/admin/impersonation", { member_id, read_only: true });
  await page.goto("/portal/new?kind=business_request");
  const title = page.locator("main").getByRole("textbox").first();
  const box = page.getByRole("region", { name: "Richieste simili già aperte" });
  await title.fill("Un portale dove i clienti seguono il loro sinistro");
  await expect(box).toContainText("Forse un’altra persona ha già chiesto una cosa simile");
  await expect(page.locator("main")).not.toContainText(open.key);
  await expect(page.locator("main")).not.toContainText("clienti auto");
  await expect(box.getByRole("list")).toHaveCount(0);
  await page.screenshot({ path: test.info().outputPath("esiste.png"), animations: "disabled" });
  expect(await axeSevere(page)).toEqual([]);
  await title.fill("Sedie nuove per la sala riunioni");
  await expect(box).toHaveCount(0);
  await call(api, "DELETE", "/api/v1/admin/impersonation");
});
