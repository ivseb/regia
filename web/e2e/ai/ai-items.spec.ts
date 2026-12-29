// La chat generale su elementi scelti: si parte da una selezione o dalla pagina aperta, si
// ragiona, e «Tiriamo le somme» prepara le modifiche che conferma la persona.
import { expect, test, type Page } from "@playwright/test";
import { call, createTenant, expectNoHorizontalScroll, login, uniq } from "../fixtures";
import { axeSevere } from "../sdlc-regulated-helpers";

test.use({ bypassCSP: true });

const shot = async (page: Page, name: string, width = 1400) => {
  await page.setViewportSize({ width, height: 900 });
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath(name + ".png") });
};

test("Assistente · si parla di più elementi scelti, si aggiungono e si tirano le somme @readability", async ({
  page,
}) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(15000);
  const api = page.request;
  const slug = uniq("ai-elementi")
    .toLowerCase()
    .replace(/[^a-z0-9-]/g, "-");
  await login(page, "admin");
  await createTenant(api, "Assicurazioni · Elementi", slug);
  await login(page, "admin", slug);
  const provider = await call<{ id: string }>(api, "POST", "/api/v1/ai/providers", { kind: "fake", name: "Finto e2e" });
  await call(api, "PUT", "/api/v1/ai/settings", {
    enabled: true,
    deep: { provider_id: provider.id, model: "fake-deep" },
  });
  const create = (title: string) =>
    call<{ key: string }>(api, "POST", "/api/v1/demand/requests", { title, description: "Testo." });
  const app = await create("App per i clienti");
  const portal = await create("Portale rifatto");
  const archive = await create("Archivio fotografico");

  await page.goto("/requests");
  await page.getByRole("checkbox", { name: new RegExp(app.key) }).click();
  await page.getByRole("checkbox", { name: new RegExp(portal.key) }).click();
  await page.getByRole("button", { name: "Parliamone" }).click();
  const chat = page.getByTestId("assistant");
  const items = chat.getByTestId("talk-items");
  await expect(items.getByRole("listitem")).toHaveCount(2);
  await expect(items).toContainText("App per i clienti");
  await shot(page, "41-scelti");
  await shot(page, "41-telefono", 375);
  await page.setViewportSize({ width: 1400, height: 900 });
  await chat.getByRole("button", { name: "Che cosa non torna?" }).click();
  await expect(chat.getByTestId("risposta")).toContainText("Parliamo di");
  await expect(chat.getByTestId("domanda")).toContainText(`${app.key}, ${portal.key}`);

  // Se ne aggiunge un altro cercandolo, e se ne toglie uno.
  await items.getByRole("combobox", { name: "Aggiungi un elemento" }).click();
  await page.keyboard.type("Archivio");
  await page.getByRole("option", { name: /Archivio fotografico/ }).click();
  await expect(items.getByRole("listitem")).toHaveCount(3);
  await items.getByRole("button", { name: new RegExp(`Togli ${portal.key}`) }).click();
  await expect(items.getByRole("listitem")).toHaveCount(2);
  expect(await axeSevere(page)).toEqual([]);
  await items.getByRole("button", { name: "Tiriamo le somme" }).click();
  await expect(chat.getByText("Ho preparato la proposta")).toBeVisible();
  await shot(page, "42-somme");
  await chat.getByRole("button", { name: "Conferma" }).click();
  await expect(chat).toContainText("Confermata e applicata");

  // Dalla pagina di un elemento la chat parte da quello; una conversazione riaperta ritrova i suoi.
  await page.goto("/e/" + archive.key);
  await page.getByTestId("apri-assistente").click();
  await expect(items.getByRole("listitem")).toHaveCount(1);
  await expect(items).toContainText("Archivio fotografico");
  await chat.getByRole("combobox", { name: "Conversazione" }).click();
  await page.getByRole("option", { name: "Che cosa non torna?" }).click();
  await expect(chat.getByTestId("domanda")).toHaveCount(2);
  await expect(items).toContainText("App per i clienti");
  await expect(items.getByRole("button", { name: `Aggiungi la pagina aperta (${archive.key})` })).toHaveCount(0);
  await shot(page, "43-pagina");
});
