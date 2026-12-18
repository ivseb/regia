// Quinta ondata di correzioni di usabilità: perimetri dei controlli con i quattro occhi (due
// esclusioni di fila restano, la riga dice «in attesa di approvazione», l'approvatore legge nomi e
// motivi), modelli comuni dei documenti dalle impostazioni, registro di audit in parole, fuoco sul
// primo campo dei moduli che si aprono.
import { test, expect } from "@playwright/test";
import { apiAs, call, login, uniq } from "../fixtures";

const UUID = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/;

test("perimetri: due esclusioni di fila restano tutte e due e l'approvatore legge nomi e motivi", async ({
  page,
  playwright,
  baseURL,
}) => {
  const co = await apiAs(playwright, baseURL!, "conformita");
  await co.req.post("/api/v1/grc/starters/dora", { data: { enable: true } });
  const ctl = await call<{ id: string; key: string }>(co.req, "POST", "/api/v1/grc/controls", {
    title: uniq("Cifratura dei backup"),
    text: "I backup sono cifrati.",
    requirements: [{ ref: "dora:Art. 9" }],
  });
  const me = await call<{ active_tenant: { member_id: string } }>(co.req, "GET", "/api/v1/me");
  await call(co.req, "PATCH", `/api/v1/grc/controls/${ctl.key}`, { owner_id: me.active_tenant.member_id });
  await call(co.req, "POST", `/api/v1/elements/${ctl.id}/transitions`, { to: "In esercizio" });

  // Prima esclusione dall'interfaccia: il fuoco va sulla motivazione, la riga resta «in attesa».
  await login(page, "conformita");
  await page.goto(`/e/${ctl.key}`);
  await page
    .getByRole("tab", { name: "Conformità" })
    .or(page.getByRole("link", { name: "Conformità", exact: true }))
    .first()
    .click();
  const riga = page.getByTestId("perimetro").first();
  await riga.getByRole("button", { name: "Non si applica qui" }).click();
  const motivo = page.getByLabel(/Perché il controllo non si applica/);
  await expect(motivo).toBeFocused();
  await motivo.fill("Backup gestiti dal fornitore, cifrati da contratto");
  await page.getByRole("button", { name: "Escludi questo perimetro" }).click();
  await expect(page.getByTestId("perimetro-in-approvazione").first()).toContainText("in attesa di approvazione");

  // Seconda esclusione, costruita sulle decisioni in vigore: non cancella la prima.
  const apps = await call<{ items: { id: string; name: string }[] }>(
    co.req,
    "GET",
    "/api/v1/architecture/applications",
  );
  const app = apps.items[0];
  test.skip(!app, "nessuna applicazione nei dati demo");
  const r = await co.req.put(`/api/v1/grc/controls/${ctl.key}/scopes`, {
    data: {
      items: [
        { scope: "application", target: app.id, status: "not_applicable", justification: "Nessun dato conservato" },
      ],
    },
  });
  expect(r.status()).toBe(202);
  const { proposal_id: id } = (await r.json()) as { proposal_id: string };
  const det = await call<{ after: { items: unknown[] } }>(co.req, "GET", `/api/v1/config-proposals/${id}`);
  expect(det.after.items).toHaveLength(2);

  // L'approvatore legge nomi e motivi, non identificativi.
  await login(page, "admin");
  await page.goto(`/configurazione/modifiche/${id}`);
  const pagina = page.getByTestId("modifica-pagina");
  await expect(pagina).toContainText(`Non si applica a`);
  await expect(pagina).toContainText(app.name);
  await expect(pagina).toContainText("Motivazione: «Nessun dato conservato»");
  await expect(pagina).toContainText("Backup gestiti dal fornitore");
  expect(await pagina.innerText()).not.toMatch(UUID);
  await co.req.post(`/api/v1/config-proposals/${id}/withdraw`);
  await co.req.dispose();
});

test("i modelli comuni dei documenti si aprono dalle impostazioni", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/configurazione");
  await page
    .getByRole("link", { name: /Modelli comuni dei documenti/ })
    .first()
    .click();
  await expect(page).toHaveURL(/\/documenti\/modelli-comuni/);
  await expect(page.getByRole("heading", { name: "Modelli comuni dei documenti", level: 1 })).toBeVisible();
  const nome = uniq("Verbale comune");
  await page.getByRole("button", { name: "Nuovo template" }).click();
  const dialogo = page.getByRole("dialog");
  await dialogo.getByLabel("Chiave").fill(`verbale_${Date.now().toString(36)}`);
  await dialogo.getByLabel("Nome").fill(nome);
  await dialogo.getByRole("button", { name: "Salva" }).click();
  await expect(page.getByText(nome)).toBeVisible();
});

test("il registro di audit dice i dettagli in parole", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/configurazione/audit");
  await page.getByRole("button", { name: "dettagli" }).first().click();
  const dettagli = page.getByTestId("dettagli-audit").first();
  await expect(dettagli).toBeVisible();
  expect(await dettagli.innerText()).not.toContain("{");
});

test("il fuoco va sul primo campo di «Nuova regola» e del santo patrono", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/configurazione/avvisi");
  await page.getByTestId("avvisi-nuova").click();
  const modulo = page.getByTestId("avvisi-modulo");
  await expect(modulo).toBeVisible();
  expect(await modulo.evaluate((f) => f.contains(document.activeElement))).toBe(true);

  await page.goto("/configurazione/calendari");
  await page.getByTestId("calendario-nuovo").click();
  await page.getByTestId("calendario-aggiungi-patron").click();
  await expect(
    page
      .getByTestId("calendario-giorno-speciale")
      .last()
      .getByLabel(/Nome del giorno speciale/),
  ).toBeFocused();
});

test("Sicurezza operativa segnala un rischio dal cruscotto dei rischi", async ({ page }) => {
  await login(page, "sicurezza");
  await page.goto("/rischi");
  await page.getByRole("link", { name: "Segnala un rischio" }).click();
  await expect(page).toHaveURL(/tab=rischi.*segnala=true|segnala=true.*tab=rischi/);
  // Il modulo è già aperto: il campo del rischio si compila subito.
  await expect(page.locator("form").getByText("Rischio", { exact: true }).first()).toBeVisible();
});
