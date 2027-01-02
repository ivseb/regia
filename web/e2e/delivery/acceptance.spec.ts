// Accettazione del business sui test (docs/test-management.md): un ciclo di tipo accettazione con i criteri
// soddisfatti si fa firmare dalla referente di business dal portale, con il solo ruolo «Richiedente»; la matrice
// di tracciabilità del progetto si apre e si scarica in CSV. Le regole (decadenza della firma, gate, permessi)
// le prova internal/itest/testmgmt_acceptance_test.go.
import { expect, test, type Page } from "@playwright/test";
import { mkdirSync } from "node:fs";
import { apiAs, call, expectNoHorizontalScroll, login, memberId, uniq } from "../fixtures";

const SHOTS = process.env.E2E_SHOTS ?? "test-results/schermate/accettazione";

async function photo(page: Page, nome: string) {
  mkdirSync(SHOTS, { recursive: true });
  for (const [w, h, tag] of [
    [1440, 900, "1440"],
    [375, 800, "375"],
  ] as const) {
    await page.setViewportSize({ width: w, height: h });
    await expectNoHorizontalScroll(page);
    await page.screenshot({ path: `${SHOTS}/${nome}-${tag}.png`, fullPage: true });
  }
  await page.setViewportSize({ width: 1440, height: 900 });
}

test("il ciclo di accettazione si chiede dal ciclo e la referente di business lo firma dal portale", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const ref = await memberId(admin.req, "Luca Neri"); // richiedente@demo.test: solo il ruolo Richiedente
  const apps = await call(admin.req, "GET", "/api/v1/architecture/applications");
  const app = apps.items[0];
  const pj = await call(admin.req, "POST", "/api/v1/projects", { title: uniq("Portale ordini"), template: "mixed" });
  await call(admin.req, "PUT", `/api/v1/elements/${pj.key}/stakeholders/business_owner`, {
    reason: "prova",
    member_id: ref,
  });

  const obiettivo = await call(admin.req, "POST", "/api/v1/work/spaces/" + "WEB" + "/items", {
    type: "story",
    title: uniq("Obiettivo del collaudo"),
  });
  const caso = await call(admin.req, "POST", "/api/v1/testing/cases", {
    verifies: [obiettivo.key],
    space: "WEB",
    title: uniq("Ordine con carta"),
    steps: [{ action: "Paga con la carta", expected: "L'ordine è confermato" }],
  });
  const nome = uniq("UAT");
  const cy = await call(admin.req, "POST", "/api/v1/testing/cycles", {
    name: nome,
    application: app.id,
    version: "1.0.0",
    kind: "acceptance",
    project: pj.key,
  });
  await call(admin.req, "POST", `/api/v1/testing/cycles/${cy.id}/items`, { cases: [caso.key] });
  const view = await call(admin.req, "GET", `/api/v1/testing/cycles/${cy.id}`);
  const run = await call(admin.req, "POST", `/api/v1/testing/items/${view.items[0].id}/runs`);
  await call(admin.req, "PUT", `/api/v1/testing/runs/${run.id}/steps/1`, { status: "passed" });
  await call(admin.req, "POST", `/api/v1/testing/runs/${run.id}/finish`, {});

  // Dal ciclo: i criteri riga per riga e la richiesta di firma.
  await login(page, "admin");
  await page.goto(`/test/cycles/${cy.id}`);
  const box = page.getByTestId("acceptance");
  await expect(box.getByTestId("criteri-uscita")).toBeVisible();
  await expect(box).toContainText("Tutti i criteri sono soddisfatti");
  await expect(page.getByTestId("accettazione-esito")).toHaveText("Non ancora chiesta");
  await photo(page, "ciclo-criteri");
  // I casi stanno sopra i criteri; a esecuzione conclusa, «Torna al ciclo» e niente vicolo cieco.
  const casesY = (await page.getByRole("region", { name: "Casi pianificati" }).boundingBox())!.y;
  expect(casesY).toBeLessThan((await box.boundingBox())!.y);
  await page.goto(`/test/runs/${run.id}`);
  const afterRun = page.getByTestId("dopo-esecuzione");
  await expect(afterRun).toContainText("Nel ciclo non restano casi da eseguire.");
  await afterRun.getByRole("link", { name: "Torna al ciclo" }).click();
  await expect(page).toHaveURL(new RegExp(`/test/cycles/${cy.id}`));
  await box.getByRole("button", { name: "Chiedi l'accettazione" }).click();
  await expect(page.getByTestId("accettazione-esito")).toHaveText(/Chiesta/);

  // Dal portale: la referente trova «Da decidere», apre il riepilogo e firma senza leggere altro.
  await login(page, "richiedente");
  const me = await call(page.request, "GET", "/api/v1/me");
  expect(me.active_tenant.permissions).not.toContain("element.read");
  await page.goto("/portal");
  const da = page.getByTestId("portale-da-decidere");
  await expect(da).toContainText(pj.key);
  await da
    .getByRole("link", { name: /Apri e decidi/ })
    .first()
    .click();
  await expect(page).toHaveURL(/\/portal\/signature\//);
  const firma = page.getByTestId("portale-firma");
  await expect(firma).toContainText(nome);
  await expect(firma.getByTestId("criteri-uscita")).toBeVisible();
  await expect(firma.getByTestId("matrice")).toHaveCount(0); // il progetto non ha ancora elementi: nessuna riga
  await photo(page, "portale-firma");
  await firma.getByLabel("Nota").fill("Provato con il mio team");
  await firma.getByRole("button", { name: "Firma" }).click();
  await page.getByTestId("firma-conferma").getByRole("button", { name: "Sì, firmo" }).click();
  await expect(page.getByTestId("firma-registrata")).toBeVisible();

  // Il ciclo risulta firmato.
  const dopo = await call(admin.req, "GET", `/api/v1/testing/cycles/${cy.id}`);
  expect(dopo.acceptance.status).toBe("signed");
  expect(dopo.acceptance.note).toBe("Provato con il mio team");
  await login(page, "admin");
  await page.goto(`/test/cycles/${cy.id}`);
  await expect(page.getByTestId("accettazione-esito")).toHaveText("Firmata");
  await photo(page, "ciclo-firmato");
});

test("un ciclo senza progetto dice chi manca, poi chi firmerà, e si fa firmare", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const ref = await memberId(admin.req, "Luca Neri");
  const title = uniq("Ordini");
  const app = await call(admin.req, "POST", "/api/v1/architecture/applications", {
    name: title,
    code: title.replace(/[^A-Za-z0-9]/g, "").slice(-12),
  });
  const caso = await call(admin.req, "POST", "/api/v1/testing/cases", {
    space: "WEB",
    title: uniq("Ordine con carta"),
    steps: [{ action: "Paga con la carta", expected: "L'ordine è confermato" }],
  });
  const cy = await call(admin.req, "POST", "/api/v1/testing/cycles", {
    name: uniq("UAT senza progetto"),
    application: app.id,
    version: "1.0.0",
    kind: "acceptance",
    exit_criteria: { requirements_covered: false },
  });
  await call(admin.req, "POST", `/api/v1/testing/cycles/${cy.id}/items`, { cases: [caso.key] });
  const view = await call(admin.req, "GET", `/api/v1/testing/cycles/${cy.id}`);
  const run = await call(admin.req, "POST", `/api/v1/testing/items/${view.items[0].id}/runs`);
  await call(admin.req, "PUT", `/api/v1/testing/runs/${run.id}/steps/1`, { status: "passed" });
  await call(admin.req, "POST", `/api/v1/testing/runs/${run.id}/finish`, {});

  await login(page, "admin");
  await page.goto(`/test/cycles/${cy.id}`);
  const missing = page.getByTestId("accettazione-manca");
  await expect(missing).toContainText("Persone e ruoli");
  await expect(page.getByRole("button", { name: "Chiedi l'accettazione" })).toHaveCount(0);
  await photo(page, "ciclo-senza-firmatario");
  await missing.getByRole("link", { name: `Apri ${title}` }).click();
  await expect(page).toHaveURL(/\/e\//);

  await call(admin.req, "PUT", `/api/v1/elements/${app.key}/stakeholders/business_owner`, {
    reason: "prova",
    member_id: ref,
  });
  await page.goto(`/test/cycles/${cy.id}`);
  await expect(page.getByTestId("accettazione-firmera")).toContainText("Firmerà Luca Neri");
  await photo(page, "ciclo-senza-progetto");
  await page.getByRole("button", { name: "Chiedi l'accettazione" }).click();
  await expect(page.getByTestId("accettazione-esito")).toHaveText(/Chiesta/);

  await login(page, "richiedente");
  await page.goto("/portal");
  await page
    .getByTestId("portale-da-decidere")
    .getByRole("listitem")
    .filter({ hasText: title })
    .getByRole("link", { name: /Apri e decidi/ })
    .click();
  const firma = page.getByTestId("portale-firma");
  await expect(firma).toContainText(`per ${title} 1.0.0`);
  await photo(page, "portale-firma-senza-progetto");
  await firma.getByRole("button", { name: "Firma" }).click();
  await page.getByTestId("firma-conferma").getByRole("button", { name: "Sì, firmo" }).click();
  await expect(page.getByTestId("firma-registrata")).toBeVisible();
});

test("matrice di tracciabilità del progetto: scheda e CSV", async ({ page, playwright, baseURL }) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const pj = await call(admin.req, "POST", "/api/v1/projects", { title: uniq("Progetto matrice"), template: "mixed" });
  await login(page, "admin");
  const link = page
    .getByRole("tab", { name: "Tracciabilità" })
    .or(page.getByRole("button", { name: "Tracciabilità", exact: true }));
  // Senza requisiti né lavoro non c'è niente da coprire: la scheda arriva con il primo.
  const empty = page.waitForResponse((r) => r.url().includes(`/projects/${pj.key}/traceability`));
  await page.goto(`/e/${pj.key}`);
  await empty;
  await expect(link).toHaveCount(0);
  const { teams } = await call(admin.req, "GET", "/api/v1/requirement-config");
  await call(admin.req, "POST", `/api/v1/elements/${pj.key}/requirements`, {
    verifier_team: teams.find((x: { archived: boolean }) => !x.archived).key,
    title: uniq("Requisito da coprire"),
    category: "Sicurezza",
    scope: "project",
  });
  await page.reload();
  await link.first().click();
  const tab = page.getByTestId("tracciabilita");
  await expect(tab).toBeVisible();
  await expect(tab.getByTestId("matrice-totali")).toBeVisible();
  await expect(tab.getByRole("link", { name: "Scarica CSV" })).toBeVisible();
  await photo(page, "matrice");
  const csv = await page.request.get(`/api/v1/projects/${pj.key}/traceability.csv`);
  expect(csv.status()).toBe(200);
  expect(csv.headers()["content-type"]).toContain("text/csv");
  expect(await csv.text()).toContain("Esito accettazione");
});
