import { expect, test, type Page } from "@playwright/test";
import { randomUUID } from "node:crypto";
import { call, createTenant, expectNoHorizontalScroll, login } from "../fixtures";
import { addPerson, axeSevere } from "../sdlc-regulated-helpers";
import { openAs, turnOnAi } from "./notebookHelpers";

// Il controllo di accessibilità inserisce uno script nella pagina.
test.use({ bypassCSP: true });

const desk = (page: Page) => page.getByTestId("discovery");

async function newTenant(page: Page) {
  const slug = "primi-passi-" + randomUUID().slice(0, 8);
  await login(page, "admin");
  await createTenant(page.request, "Assicurazioni · Primi passi", slug);
  await login(page, "admin", slug);
  await call(page.request, "PUT", "/api/v1/tenant/modules", { modules: { discovery: true } });
  await addPerson(page.request, "dm@demo.test", "Anna Neri", ["editor"]);
  await addPerson(page.request, "pmo@demo.test", "Carla Riva", ["viewer"]);
  return slug;
}

test("Discovery · dal problema ai file letti, senza configurare niente @readability", async ({ page }) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(15000);
  const slug = await newTenant(page);
  await turnOnAi(page, slug);
  await page.goto("/discovery");
  // La prima volta non c'è niente da cercare: si vede subito il modulo per cominciare.
  await expect(page.getByRole("searchbox", { name: "Cerca Discovery" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Comincia", exact: true })).toBeDisabled();
  await page.getByLabel("Da dove partiamo?").fill("I clienti chiamano per sapere a che punto sono.");
  await page.getByRole("button", { name: "Comincia", exact: true }).click();
  // Il nome non si chiede: lo propone Regia e si cambia dove si legge.
  const intent = desk(page).getByTestId("discovery-intent");
  await expect(intent.getByRole("heading", { level: 1 })).toHaveText("Nome: che punto sono", { timeout: 20000 });
  await expect(intent).toContainText("Nome proposto da Regia");
  await intent.getByRole("button", { name: "Cambia nome e problema" }).click();
  await desk(page).getByLabel("Come la chiami?").fill("App per i clienti");
  await desk(page).getByRole("button", { name: "Salva", exact: true }).click();
  await expect(intent.getByRole("heading", { level: 1 })).toHaveText("App per i clienti");
  await expect(intent).not.toContainText("proposto da Regia");
  const begin = desk(page).getByTestId("discovery-begin");
  await expect(begin).toContainText("Comincia da quello che hai già");
  await expectNoHorizontalScroll(page);
  expect(await axeSevere(page)).toEqual([]);
  await begin.getByRole("button", { name: "Carica i file" }).click();
  await expect(begin).toHaveCount(0);
  const file = (name: string, text: string) => ({ name, mimeType: "text/plain", buffer: Buffer.from(text) });
  await desk(page)
    .getByLabel("Scegli i file")
    .setInputFiles([
      file(
        "01-call_clienti.vtt",
        "WEBVTT\n\n00:01:05.000 --> 00:01:12.000\nMarta: I clienti chiamano tre volte al giorno.\n",
      ),
      file("reclami-estate.md", "I reclami di luglio parlano quasi tutti delle foto."),
    ]);
  // Il nome del file diventa un titolo leggibile e la trascrizione si riconosce da sola.
  await expect(desk(page).getByRole("button", { name: /^01 call clienti/ })).toContainText("Trascrizione");
  await expect(desk(page).getByRole("button", { name: /^reclami estate/ })).toContainText("Documento");
  const all = desk(page).getByTestId("discovery-read-all");
  await expect(all).toContainText("Ci sono 2 testi da leggere");
  await all.getByRole("button", { name: "Leggili tutti per me" }).click();
  await all.getByRole("button", { name: "Va bene, procedi" }).click();
  await expect(all).toHaveCount(0, { timeout: 60000 });

  await desk(page).getByRole("button", { name: "Il quadro", exact: true }).click();
  await desk(page)
    .getByTestId("discovery-today")
    .getByRole("button", { name: /reclami estate/ })
    .click();
  await expect(desk(page).getByTestId("discovery-finding")).toHaveCount(1);
  // Anche in un file Markdown, già impaginato, la frase citata si ritrova evidenziata.
  await desk(page).getByTestId("discovery-finding").getByRole("button", { name: "Leggi nel testo" }).click();
  await expect(desk(page).getByTestId("discovery-markdown")).toContainText("parlano quasi tutti delle foto");
  expect(await page.evaluate(() => CSS.highlights.get("discovery-focus")?.size)).toBe(1);

  // Il quadro mette insieme i due testi; chi ha già detto di sì non deve ripeterlo.
  await desk(page).getByRole("button", { name: "Il quadro", exact: true }).click();
  await expect(desk(page).getByTestId("discovery-quick")).toHaveCount(0);
  await desk(page).getByRole("button", { name: "Fammi il quadro" }).click();
  await expect(desk(page).getByTestId("discovery-picture")).toContainText("Che cosa blocca", { timeout: 60000 });
  // Le domande pronte stanno nella chat.
  await page.getByTestId("discovery-guide").click();
  const chat = page.getByTestId("discovery-chat");
  await chat.getByRole("button", { name: /Che cosa ne esce, in breve/ }).click();
  await expect(chat.getByTestId("discovery-text")).toHaveCount(1);
  await expect(chat).toContainText("Che cosa ne esce, in breve?");
});

test("Discovery · si comincia dai soli file, e un file che non entra non ferma gli altri", async ({ page }) => {
  test.setTimeout(90000);
  page.setDefaultTimeout(15000);
  await newTenant(page);
  await page.goto("/discovery");
  const start = page.getByRole("button", { name: "Comincia", exact: true });
  const picker = page.getByLabel("File da cui partire").and(page.locator("input"));
  await picker.setInputFiles([
    { name: "reclami.txt", mimeType: "text/plain", buffer: Buffer.from("Le foto si rifanno due volte su tre.") },
    { name: "rotto.pdf", mimeType: "application/pdf", buffer: Buffer.from("non è un pdf") },
    { name: "di-troppo.txt", mimeType: "text/plain", buffer: Buffer.from("Questo lo tolgo.") },
  ]);
  await page.getByRole("button", { name: "Togli di-troppo.txt" }).click();
  await expect(page.getByRole("list", { name: "File da cui partire" }).getByRole("listitem")).toHaveCount(2);
  expect(await axeSevere(page)).toEqual([]);
  await start.click();
  const refused = page.getByRole("alert").filter({ hasText: "questi file non sono entrati" });
  await expect(refused).toContainText("rotto.pdf");
  await expect(refused).not.toContainText("reclami.txt");
  await refused.getByRole("button", { name: "Vai avanti" }).click();
  // Senza AI resta un nome generico e il problema si scrive a mano, quando si vuole.
  const intent = desk(page).getByTestId("discovery-intent");
  await expect(intent.getByRole("heading", { level: 1 })).toHaveText("Nuova Discovery");
  await intent.getByRole("button", { name: "Scrivi qual è il problema" }).click();
  await desk(page).getByLabel("Quale problema vuoi risolvere?").fill("Le foto dei sinistri si rifanno troppo spesso.");
  await desk(page).getByRole("button", { name: "Salva", exact: true }).click();
  await expect(intent).toContainText("Le foto dei sinistri si rifanno troppo spesso.");
  await desk(page).getByRole("button", { name: "Incontri e materiale", exact: true }).click();
  await expect(desk(page).getByRole("button", { name: /^reclami/ })).toBeVisible();
});

test("Discovery · chi può crearla si sceglie in Configurazione", async ({ page, browser }) => {
  test.setTimeout(90000);
  page.setDefaultTimeout(15000);
  const slug = await newTenant(page);
  const reader = await openAs(browser, "pmo", slug, "/discovery");
  await expect(reader.getByText("Per crearne una chiedi a chi amministra")).toBeVisible();
  await login(page, "admin", slug);
  await page.goto("/settings/discovery");
  await expect(page.getByLabel("Chi può aprire una richiesta")).toBeChecked();
  expect(await axeSevere(page)).toEqual([]);
  await page.getByLabel("Solo chi scelgo io").check();
  await page.getByRole("combobox", { name: "Che cosa aggiungere" }).click();
  await page.getByRole("option", { name: "Persona" }).click();
  await page.getByRole("combobox", { name: "Chi può creare" }).click();
  await page.keyboard.type("Carla");
  await page.getByRole("option", { name: /Carla Riva/ }).click();
  await page.getByRole("button", { name: "Aggiungi", exact: true }).click();
  await page.getByRole("button", { name: "Salva", exact: true }).click();
  await expect(page.getByText("Salvato.")).toBeVisible();
  await reader.reload();
  await expect(reader.getByRole("button", { name: "Comincia", exact: true })).toBeVisible();
  const owner = await openAs(browser, "dm", slug, "/discovery");
  await expect(owner.getByText("Per crearne una chiedi a chi amministra")).toBeVisible();
});

test("Discovery · un invito dice chi, che cosa può fare e perché, e parte solo dal pulsante", async ({
  page,
  browser,
}) => {
  test.setTimeout(90000);
  page.setDefaultTimeout(15000);
  const slug = await newTenant(page);
  const { active_tenant } = await login(page, "dm", slug);
  const { id } = await call(page.request, "POST", "/api/v1/discovery", {
    action: "create",
    tenant: active_tenant!.tenant_id,
    title: "App per i clienti",
    text: "I clienti chiamano per sapere a che punto sono.",
  });
  await page.goto("/discovery?id=" + id + "&view=people");
  const invite = desk(page).getByRole("button", { name: "Invita", exact: true });
  await page.getByRole("combobox", { name: "Una persona" }).click();
  await page.keyboard.type("Carla");
  await page.getByRole("option", { name: /Carla Riva/ }).click();
  await expect(invite).toBeDisabled();
  await page.getByLabel("Perché partecipa").fill("Conosce il lavoro dei liquidatori");
  await invite.click();
  await expect(desk(page).getByRole("combobox", { name: /Carla Riva/ })).toBeVisible();
  const guest = await openAs(browser, "pmo", slug, "/discovery");
  await expect(guest.getByText("App per i clienti")).toBeVisible();
});
