// Configurazione di governance, finanza, rischi e conformità: le pagine vuote dicono da dove si comincia, i comandi
// compaiono solo a chi il server li accetta, le parole sono quelle di chi legge.
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login, uniq } from "../fixtures";

const SHOTS = "test-results/schermate/configurazione-governance";
const shot = (page: Page, name: string) =>
  page.screenshot({ path: `${SHOTS}/${name}.png`, fullPage: true, animations: "disabled" });

test("organizzazione nuova: organi e campagne dicono da dove si comincia", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const slug = `gov-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
  await createTenant(req, uniq("Org vuota"), slug);
  await req.dispose();
  await login(page, "admin", slug);

  const { items } = await call<{ items: { id: string }[] }>(page.request, "GET", "/api/v1/governance/bodies");
  for (const b of items) await call(page.request, "PATCH", `/api/v1/governance/bodies/${b.id}`, { archived: true });
  await page.goto("/governance");
  const empty = page.getByTestId("stato-vuoto");
  await expect(empty.getByText("Nessun organo: serve solo se da voi si decide insieme")).toBeVisible();
  await expect(page.getByTestId("calendario-organi")).toHaveCount(0);
  await expect(empty.getByRole("link", { name: "Scegli chi decide in «Chi approva»" })).toHaveAttribute(
    "href",
    "/settings/who-approves",
  );
  await expectNoHorizontalScroll(page);
  await shot(page, "organi-vuoto");
  await empty.getByRole("button", { name: "Crea il primo organo" }).click();
  await expect(empty).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Annulla" }).first()).toBeVisible();

  await page.goto("/campaigns");
  await page.getByTestId("nuova-campagna").click();
  await expect(page.getByText("Non c'è ancora nessun esercizio")).toBeVisible();
  await expect(page.getByTestId("form-nuova-campagna")).toHaveCount(0);
  await shot(page, "campagne-senza-esercizi");
  await page.getByRole("link", { name: "Crea l'esercizio in Finanza" }).click();
  await expect(page).toHaveURL(/\/finance/);

  // Senza comitati la soglia dei trasferimenti avvisa, invece di proporre comitati che non ci sono.
  await page.goto("/finance?tab=structure");
  const budget = page.getByRole("region", { name: "Budget per area" });
  await expect(budget.getByText("Chi approva sopra la soglia")).toHaveCount(0);
  await budget.getByPlaceholder("nessuna soglia").fill("1000");
  await expect(budget.getByText("Non avete comitati attivi")).toBeVisible();
  await shot(page, "finanza-struttura");
});

test("finanza: una categoria si rinomina, un cambio sbagliato si toglie", async ({ page }) => {
  await login(page, "admin");
  const name = uniq("Categoria");
  await call(page.request, "POST", "/api/v1/finance/categories", {
    name,
    code: "",
    nature: "opex",
    sourcing: "internal",
  });
  await call(page.request, "PUT", "/api/v1/finance/exchange-rates", {
    currency: "ISK",
    valid_on: "2031-01-01",
    rate_to_base: 0.007,
  });
  await page.goto("/finance?tab=structure");
  await page.getByRole("button", { name: `Rinomina la categoria ${name}` }).click();
  const form = page.getByRole("form", { name: `Rinomina la categoria ${name}` });
  await form.getByLabel("Nome").fill(`${name} nuova`);
  await form.getByRole("button", { name: "Salva" }).click();
  await expect(page.getByRole("cell", { name: `${name} nuova`, exact: true })).toBeVisible();

  const row = page.getByRole("row").filter({ hasText: "ISK" });
  await shot(page, "finanza-cambi");
  await row.getByRole("button", { name: /^Togli il cambio ISK/ }).click();
  await expect(row).toHaveCount(0);
});

test("continuità: chi non lavora sulla conformità non vede errori né la sezione dei controlli", async ({ page }) => {
  await login(page, "admin");
  let single = 0;
  page.on("request", (r) => {
    if (/\/api\/v1\/grc\/controls\/[^/]+$/.test(r.url())) single++;
  });
  await page.goto("/settings/continuity");
  await expect(page.getByTestId("continuita-collettori")).toBeVisible();
  expect(single, "un controllo alla volta").toBe(0);

  // Le sigle si leggono con le parole accanto, dove si scrivono i valori.
  const cap = await call(page.request, "POST", "/api/v1/architecture/capabilities", { name: uniq("Pagamenti") });
  const bia = await call(page.request, "POST", "/api/v1/continuity/bia", { capability: cap.id });
  await page.goto(`/e/${bia.key}`);
  const impact = page.getByRole("region", { name: "Impatto nel tempo" });
  for (const label of ["Fermo massimo (MTPD)", "Ripartire entro (RTO)", "Dati che si possono perdere (RPO)"])
    await expect(impact.getByText(label).first()).toBeVisible();
  await shot(page, "bia-sigle");
  await page.goto("/architecture/continuity/bia");
  await expect(page.getByText(bia.key).first()).toBeVisible();
  await shot(page, "bia-elenco");

  await login(page, "continuita");
  const refused: string[] = [];
  page.on("response", (r) => {
    if (r.status() === 403) refused.push(r.url());
  });
  await page.goto("/settings/continuity");
  await expect(page.getByText("Critica con fermo massimo (MTPD) entro").first()).toBeVisible();
  await expect(page.getByTestId("continuita-collettori")).toHaveCount(0);
  expect(refused).toEqual([]);
  await shot(page, "continuita-configurazione");
});

test("classi di deroga: chi non le gestisce le legge senza comandi", async ({ page }) => {
  await login(page, "devsecops");
  const name = uniq("Deroga breve");
  await call(page.request, "POST", "/api/v1/waiver-classes", {
    key: `breve_${Date.now().toString(36)}`,
    name,
    applies_to: ["requirement"],
    condition: "renewal: >90",
    max_days: 30,
    max_renewals: 1,
    notice_days: 7,
    body_kind: "",
    ratify_in_meeting: false,
    source: "",
  });
  await page.goto("/settings/waivers");
  await expect(page.getByTestId("deroghe-classe-nuova")).toBeVisible();

  await login(page, "revisore");
  await page.goto("/settings/waivers");
  const first = page.getByTestId("deroghe-classe").filter({ hasText: name });
  await expect(first).toBeVisible();
  await expect(first).toContainText("un rinnovo");
  await expect(page.getByTestId("deroghe-classe-nuova")).toHaveCount(0);
  await first.getByRole("button").first().click();
  await expect(page.getByTestId("deroghe-classe-editor")).toBeVisible();
  await expect(page.getByTestId("deroghe-classe-salva")).toHaveCount(0);
  await shot(page, "deroghe-sola-lettura");
});

test("conformità e rischi: ogni impostazione sta nella sua pagina, con parole leggibili", async ({ page }) => {
  await login(page, "conformita");
  await page.goto("/compliance?tab=evidence");
  await expect(page.getByTestId("conformita-impostazioni")).toBeVisible();
  await shot(page, "conformita-evidenze");

  await login(page, "admin");
  await page.goto("/risks?tab=settings");
  await expect(page.getByText(/Criteri soddisfatti/).first()).toBeVisible();
  await expect(page.getByText(/criteria.met/i)).toHaveCount(0);
  await expect(page.getByTestId("conformita-impostazioni")).toHaveCount(0);
  await shot(page, "rischi-impostazioni");

  // Un catalogo nuovo non nasce affidato a un team: lo sceglie chi lo scrive.
  await page.goto("/settings/requirements?tab=catalogs&catalog=prova_vuota");
  const entry = page.getByTestId("voce").first();
  await expect(entry).toBeVisible();
  await expect(entry.getByText("security", { exact: true })).toHaveCount(0);
  await expect(entry.getByText("Sicurezza", { exact: true })).toHaveCount(0);
  await shot(page, "catalogo-nuovo");
});

test("da telefono il titolo di una seduta non finisce sotto il conto delle decisioni", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await login(page, "admin");
  const { items } = await call<{ items: { id: string; archived: boolean }[] }>(
    page.request,
    "GET",
    "/api/v1/governance/bodies",
  );
  const m = await call<{ id: string }>(page.request, "POST", "/api/v1/governance/meetings", {
    body_id: items.find((b) => !b.archived)!.id,
    title: uniq("Comitato straordinario investimenti"),
    scheduled_at: new Date(Date.now() + 5 * 86_400_000).toISOString(),
    location: "",
    link: "",
    propose: false,
  });
  await page.goto("/governance");
  const row = page
    .getByTestId("calendario-elenco")
    .locator("li", { has: page.locator(`a[href="/governance/meetings/${m.id}"]`) });
  await expect(row).toBeVisible();
  const title = (await row.getByText(/Comitato straordinario/).boundingBox())!;
  const count = (await row.getByText(/decisi/).boundingBox())!;
  expect(title.y + title.height).toBeLessThanOrEqual(count.y + 1);
});
