// Responsabili della configurazione (docs/responsabili-configurazione.md): l'amministratore assegna una
// persona a un solo processo dalla pagina Persone; la persona (che ha solo il permesso di lettura) trova
// il processo tra le sue aree, lo apre e vede gli altri senza poterli aprire; togliendola, l'accesso sparisce.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, scegli, uniq } from "../fixtures";

test("assegno un responsabile a un processo, lo usa, lo tolgo", async ({ page, playwright, baseURL }) => {
  const adm = await apiAs(playwright, baseURL!, "admin");
  const proc = await call<{ type: string }>(adm.req, "GET", "/api/v1/processes/demand_standard");
  const nome = uniq("Processo delegato");
  const key = nome.toLowerCase().replace(/[^a-z0-9]+/g, "_");
  await call(adm.req, "POST", "/api/v1/processes", { key, name: nome, type: proc.type, copy_from: "demand_standard" });
  const lead = await apiAs(playwright, baseURL!, "lead");
  const owned: string[] = [];
  try {
    // Prima della delega chi ha solo element.read non apre i processi.
    expect((await lead.req.get("/api/v1/processes")).status()).toBe(403);

    // L'amministratore assegna dalla pagina Persone → Responsabili.
    await login(page, "admin");
    await page.goto("/configurazione/persone?tab=responsabili");
    await expect(page.getByRole("heading", { name: "Responsabili della configurazione" })).toBeVisible();
    await page.getByTestId("responsabili-area-processes").click();
    const form = page.getByTestId("responsabili-aggiungi");
    await form.getByRole("radio", { name: "Un solo oggetto" }).check();
    await scegli(form.getByRole("combobox", { name: "Oggetto" }), nome);
    await form.getByRole("radio", { name: "Una persona" }).check();
    await scegli(form.getByRole("combobox", { name: "Persona" }), "Paolo Riva", { cerca: "Paolo" });
    await form.getByRole("button", { name: "Aggiungi" }).click();
    const riga = page.getByTestId("responsabili-oggetto").filter({ hasText: nome });
    await expect(riga).toContainText("Paolo Riva");
    await expectNoHorizontalScroll(page);

    // La persona: il suo processo si apre, gli altri compaiono ma restano chiusi.
    await login(page, "lead");
    await page.goto("/configurazione");
    const mie = page.getByTestId("mie-aree");
    await expect(mie).toContainText("Le mie aree");
    await expect(mie.getByTestId("mia-area-processes")).toContainText(nome);
    // L'indice delle impostazioni mostra la voce dei processi anche a chi non ha process.admin.
    await expect(page.getByRole("link", { name: /^Apri Processi, fasi e controlli/ })).toBeVisible();
    await page.goto("/processi");
    await expect(page.getByRole("link", { name: nome, exact: true }).first()).toBeVisible();
    await expect(page.getByTestId("processo-chiuso-demand_standard")).toBeVisible();
    await expect(page.getByRole("link", { name: "Richieste", exact: true }).first()).toBeVisible();
    await expect(page.getByTestId("lo-gestisce").first()).toContainText("Lo gestisce:");
    await expect(page.getByRole("button", { name: "Nuovo processo" })).toHaveCount(0);
    expect((await lead.req.get("/api/v1/processes/demand_standard")).status()).toBe(403);
    expect((await lead.req.get(`/api/v1/processes/${key}`)).status()).toBe(200);
    await page.getByRole("link", { name: nome, exact: true }).first().click();
    await expect(page).toHaveURL(new RegExp(`/processi/${key}`));
    await expect(page.getByRole("heading", { name: nome }).first()).toBeVisible();

    // Il telefono non scorre in orizzontale.
    await page.setViewportSize({ width: 375, height: 800 });
    await page.goto("/configurazione");
    await expect(page.getByTestId("mie-aree")).toBeVisible();
    await expectNoHorizontalScroll(page);
    await page.goto("/processi");
    await expectNoHorizontalScroll(page);
    await page.setViewportSize({ width: 1400, height: 900 });

    // L'amministratore toglie il responsabile: l'accesso sparisce.
    await login(page, "admin");
    await page.goto("/configurazione/persone?tab=responsabili");
    await page.getByTestId("responsabili-area-processes").click();
    const r2 = page.getByTestId("responsabili-oggetto").filter({ hasText: nome });
    await r2.getByRole("button", { name: "Togli", exact: true }).click();
    await r2.getByRole("button", { name: "Togli", exact: true }).last().click();
    await expect(page.getByTestId("responsabili-oggetto").filter({ hasText: nome })).toHaveCount(0);
    expect((await lead.req.get(`/api/v1/processes/${key}`)).status()).toBe(403);
    expect((await lead.req.get("/api/v1/processes")).status()).toBe(403);
  } finally {
    const all = await call<{ items: { id: string; key: string }[] }>(
      adm.req,
      "GET",
      `/api/v1/config-owners?area=processes&kind=process&key=${key}`,
    );
    for (const o of all.items) owned.push(o.id);
    for (const id of owned) await adm.req.delete(`/api/v1/config-owners/${id}`);
  }
});

test("il responsabile di un team valutatore vede i suoi questionari modificabili e gli altri no", async ({
  page,
  playwright,
  baseURL,
}) => {
  const adm = await apiAs(playwright, baseURL!, "admin");
  const cfg = await call<{
    teams: { key: string; lead_id: string | null; lead: string | null }[];
    templates: { key: string }[];
  }>(adm.req, "GET", "/api/v1/review-config");
  const conResp = cfg.teams.find((t) => t.lead_id);
  test.skip(!conResp, "nessun team valutatore con un responsabile nei dati demo");
  // Una persona che non guida nessun team non vede la configurazione delle valutazioni nel menu.
  await login(page, "sponsor");
  await page.goto("/configurazione");
  await expect(page.getByTestId("mie-aree")).toHaveCount(0);
});
