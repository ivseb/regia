// Il business chiede altri soldi dal portale: la nuova versione del budget va alla firma, il progetto continua con i soldi di prima
// e, firmata, li ha. Se chi firma dice di no, tutti leggono il motivo. Chi guida il progetto propone di chiuderlo e decide il business.
import { test, expect, type APIRequestContext, type Browser, type Page } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, uniq } from "../fixtures";
import { projectFromRequest } from "../projectFromRequest";

const approved = async (admin: APIRequestContext, project: string) =>
  (
    await call<{ numbers: { budget: { approved_cents: number } } }>(
      admin,
      "GET",
      `/api/v1/projects/${project}/overview`,
    )
  ).numbers.budget.approved_cents;

async function photo(page: Page, name: string) {
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: `test-results/soldi-in-piu-${name}.png`, fullPage: true });
  await page.setViewportSize({ width: 375, height: 800 });
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: `test-results/soldi-in-piu-${name}-375.png`, fullPage: true });
  await page.setViewportSize({ width: 1400, height: 900 });
}

async function asks(page: Page, admin: APIRequestContext, key: string, project: string) {
  await call(admin, "POST", `/api/v1/projects/${project}/return`, {
    reason: "Il collaudo non ci sta",
    alternatives: [],
  });
  await login(page, "richiedente");
  await page.goto(`/portal/requests/${key}`);
  const box = page.getByTestId("portale-ritorno");
  await box.getByTestId("ritorno-scelta-variation").check();
  await box.getByTestId("ritorno-extra-budget").fill("20000");
  await box.getByTestId("ritorno-nota").fill("Serve il collaudo con i clienti");
  await photo(page, "scelta");
  await box.getByTestId("ritorno-decidi").click();
  await expect(page.getByTestId("soldi-chiesti-submitted")).toContainText("in più aspettano la firma di");
  await expect(page.getByTestId("soldi-chiesti-submitted")).toContainText("20.000");
  await photo(page, "portale");
}

/** Chi firma apre la richiesta dal portale e decide. */
async function signs(browser: Browser, baseURL: string, key: string, button: RegExp, note: string) {
  const ctx = await browser.newContext({ baseURL, viewport: { width: 1400, height: 900 } });
  const page = await ctx.newPage();
  await login(page, "sponsor");
  await page.goto(`/portal/requests/${key}`);
  const why = page.getByTestId("decisione-soldi-in-piu").first();
  await expect(why).toContainText("20.000 € in più");
  const item = page.getByTestId("portale-decisione").filter({ has: page.getByTestId("decisione-soldi-in-piu") });
  await expect(item.getByTestId("firma-fatti")).toContainText("Serve il collaudo con i clienti");
  await photo(page, "firma");
  await item.getByLabel("Nota o condizioni").fill(note);
  await item.getByRole("button", { name: button }).first().click();
  await expect(page.getByTestId("decisione-soldi-in-piu")).toHaveCount(0);
  await ctx.close();
}

test("il business chiede 20.000 euro in più, chi firma li approva e il progetto li ha", async ({
  page,
  browser,
  playwright,
  baseURL,
}) => {
  const { admin, key, project } = await projectFromRequest(playwright, baseURL!, uniq("Portale con più soldi"));
  const before = await approved(admin, project);
  await asks(page, admin, key, project);
  expect(await approved(admin, project)).toBe(before);
  await signs(browser, baseURL!, key, /^Approva/, "Va bene");
  expect(await approved(admin, project)).toBe(before + 2_000_000);
  await page.reload();
  await expect(page.getByTestId("soldi-chiesti-approved")).toContainText("in più per il progetto");
  await login(page, "admin");
  await page.goto(`/e/${project}`);
  await expect(page.getByTestId("soldi-chiesti-approved")).toBeVisible();
  await photo(page, "progetto");
});

test("chi firma dice di no: restano i soldi di prima e il portale dice perché", async ({
  page,
  browser,
  playwright,
  baseURL,
}) => {
  const { admin, key, project } = await projectFromRequest(playwright, baseURL!, uniq("Portale senza più soldi"));
  const before = await approved(admin, project);
  await asks(page, admin, key, project);
  await signs(browser, baseURL!, key, /^Respingi/, "Quest'anno non ce la facciamo");
  await page.reload();
  await expect(page.getByTestId("soldi-chiesti-rejected")).toContainText("restano i soldi di prima");
  await expect(page.getByTestId("soldi-chiesti-rejected")).toContainText("Quest'anno non ce la facciamo");
  expect(await approved(admin, project)).toBe(before);
});

test("chi guida il progetto propone di chiuderlo e il business conferma dal portale", async ({
  page,
  browser,
  playwright,
  baseURL,
}) => {
  const { admin, key, project } = await projectFromRequest(playwright, baseURL!, uniq("Portale da chiudere"));
  const lead = await apiAs(playwright, baseURL!, "lead");
  await call(admin, "PUT", `/api/v1/elements/${project}/stakeholders/project_manager`, {
    reason: "Guida il progetto",
    member_id: lead.me.active_tenant!.member_id,
  });
  await login(page, "lead");
  await page.goto(`/e/${project}`);
  await expect(page.getByTestId("chi-chiude")).toContainText("La chiusura la decide il business");
  await page.getByTestId("ritorno-chiudi").click();
  const form = page.getByTestId("restituzione-form");
  await form.getByTestId("restituzione-motivo").fill("Il fornitore ha chiuso");
  await photo(page, "proposta");
  await form.getByTestId("restituzione-conferma").click();
  await expect(page.getByTestId("ritorno-attesa")).toContainText("Il business deve dire se chiudere il progetto");
  const state = () =>
    call<{ element: { state: string } }>(admin, "GET", `/api/v1/elements/${project}`).then((d) => d.element.state);
  const before = await state();

  const ctx = await browser.newContext({ baseURL, viewport: { width: 1400, height: 900 } });
  const portal = await ctx.newPage();
  await login(portal, "richiedente");
  await portal.goto(`/portal/requests/${key}`);
  const box = portal.getByTestId("portale-ritorno");
  await expect(box).toContainText("Il fornitore ha chiuso");
  await photo(portal, "conferma-chiusura");
  await box.getByTestId("ritorno-nota").fill("D'accordo, ci fermiamo");
  await box.getByTestId("ritorno-decidi").click();
  await expect(portal.getByTestId("portale-ritorno")).toHaveCount(0);
  expect(await state()).not.toBe(before);
  await ctx.close();
});

test("the assigned step supplies both the budget and its scope before signing", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { admin, key, project } = await projectFromRequest(playwright, baseURL!, uniq("Budget con due firme"));
  await asks(page, admin, key, project);
  await login(page, "admin");
  // Il primo passo è già firmato da un'altra persona. Il passo reale resta quello su cui decidere.
  await page.route(`**/api/v1/elements/${key}`, async (route) => {
    const response = await route.fetch();
    const detail = await response.json();
    const approval = detail.approvals.find(
      (a: { subject: string; status: string }) => a.subject === "budget" && a.status === "pending",
    );
    const first = { ...approval.steps[0], id: "previous", can_decide: false, decision: "approved" };
    approval.steps.unshift(first);
    await route.fulfill({ response, json: detail });
  });
  // Un errore nel leggere le modifiche non equivale a un budget senza variazioni. Il servizio resta fermo finché non si
  // riprova: anche la pagina iniziale legge questi dati, e un errore solo se lo prenderebbe lei.
  let down = true;
  await page.route("**/api/v1/approvals/steps/*/budget-ask", (route) =>
    down ? route.fulfill({ status: 503, json: { detail: "Servizio indisponibile" } }) : route.continue(),
  );
  await page.goto(`/e/${key}?tab=approvals`);
  const retry = page.getByRole("button", { name: "Riprova a caricare i dati della firma" }).first();
  await expect(retry).toBeVisible();
  await expect(page.locator("[data-decision]")).toHaveCount(0);
  down = false;
  await retry.click();
  await expect(page.getByTestId("decisione-soldi-in-piu").first()).toContainText("20.000");
  await expect(page.locator("[data-decision]").first()).toBeVisible();
});
