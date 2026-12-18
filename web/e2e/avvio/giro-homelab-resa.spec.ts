// Giro sul Home lab, resa: il rilievo di penetration test inserito a mano entra nell'elenco delle
// vulnerabilità; gli interventi, il dialogo del rilievo, i rilasci con «cosa è stato
// rilasciato» e il contesto dell'applicazione non scorrono in orizzontale a 375 px.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, scegli, uniq } from "../fixtures";
import { reteFerma } from "../fixtures";

const MOBILE = { width: 375, height: 812 };

test("vulnerabilità: un rilievo di penetration test si aggiunge a mano e compare nell'elenco", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const { items } = await call<{ items: { key: string; name: string }[] }>(
    req,
    "GET",
    "/api/v1/architecture/applications",
  );
  expect(items.length).toBeGreaterThan(0);
  const app = items[0];
  const ref = uniq("PT").toUpperCase();
  await login(page, "admin");
  await page.goto("/devsecops/vulnerabilita?vista=elenco");
  await page.getByTestId("nuovo-rilievo").click();
  const dialog = page.getByRole("dialog", { name: "Aggiungi un rilievo a mano" });
  const registra = dialog.getByRole("button", { name: "Registra il rilievo" });
  await expect(registra, "senza applicazione, gravità e titolo non si registra").toBeDisabled();
  const campo = (nome: string) =>
    dialog.locator("label").filter({ hasText: nome }).locator("button, [role=combobox], select").first();
  await scegli(campo("Applicazione"), app.name);
  await scegli(campo("Gravità"), "Alta");
  await dialog.getByLabel("Che cosa è stato trovato").fill("Accesso agli ordini senza autenticazione");
  await dialog.getByLabel("Identificativo nel rapporto").fill(ref);
  await dialog.getByLabel("Chi lo ha trovato").fill("Verifiche Srl");
  await registra.click();
  await expect(dialog).toHaveCount(0);
  await expect(page.getByRole("status").filter({ hasText: ref })).toBeVisible();

  await page.goto(`/devsecops/vulnerabilita?q=${encodeURIComponent(ref)}`);
  const row = page
    .locator("li")
    .filter({ has: page.getByRole("button", { name: new RegExp(ref) }) })
    .first();
  await row.getByRole("button", { name: new RegExp(ref) }).click();
  const info = row.getByTestId("rilievo-info");
  await expect(info).toContainText("Penetration test");
  await expect(info).toContainText("Verifiche Srl");
});

test("a 375 px interventi, rilievo, rilasci e contesto dell'applicazione non scorrono in orizzontale", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  await page.setViewportSize(MOBILE);
  await login(page, "admin");

  await page.goto("/devsecops/vulnerabilita?tutte=1");
  await expect(page.getByTestId("intervento").first()).toBeVisible();
  await reteFerma(page);
  await expectNoHorizontalScroll(page);
  await page.getByTestId("vulnerabilita-altro").getByRole("link", { name: "Elenco completo" }).click();
  await page.getByTestId("nuovo-rilievo").click();
  await expect(page.getByTestId("rilievo-form")).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.keyboard.press("Escape");

  for (const path of ["/rilasci", "/rilasci?elenco=1"]) {
    await page.goto(path);
    await reteFerma(page);
    await expectNoHorizontalScroll(page);
  }
  const rel = await call<{ items: { id: string }[] }>(req, "GET", "/api/v1/devsecops/releases");
  if (rel.items.length > 0) {
    await page.goto(`/rilasci/${rel.items[0].id}`);
    // «Cosa è stato rilasciato» c'è solo se il rilascio ha dati di confronto: con i dati condivisi
    // della CI il primo dell'elenco può essere un rilascio scritto a mano, senza.
    const det = await call<{ changes?: unknown }>(req, "GET", `/api/v1/devsecops/releases/${rel.items[0].id}`);
    if (det.changes) await expect(page.getByTestId("cosa-rilasciato")).toBeVisible();
    else await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await reteFerma(page);
    await expectNoHorizontalScroll(page);
  }

  const apps = await call<{ items: { key: string }[] }>(req, "GET", "/api/v1/architecture/applications");
  for (const scheda of ["dettagli", "produzione"]) {
    await page.goto(`/e/${apps.items[0].key}?scheda=${scheda}`);
    await reteFerma(page);
    await expectNoHorizontalScroll(page);
  }
});
