// Campagna di demand per esercizio: si crea dall'esercizio, si apre, il censimento mette le
// richieste in ordine con la linea del plafond tracciata tra due righe, la chiusura scrive la baseline. A 375 px
// il censimento è una lista a schede, senza scorrimento orizzontale.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, scegli, uniq } from "../fixtures";
import { newOrganization } from "../sdlc-regulated-helpers";

test("campagna: creazione, apertura, censimento con la linea, chiusura con la baseline e 375 px", async ({
  page,
  playwright,
  baseURL,
}) => {
  // In un'organizzazione nuova: una campagna decide anche che cosa mostra il Portafoglio, che altre prove guardano.
  const first = await apiAs(playwright, baseURL!, "admin");
  const org = await newOrganization(first.req);
  await first.req.dispose();
  const { req } = await apiAs(playwright, baseURL!, "admin", org.slug);
  // Un esercizio lontano dall'anno corrente (gli esercizi non si sovrappongono), con un plafond di 1.000 €. Resta «in
  // pianificazione»: budgetApprovato degli altri test prende il primo esercizio aperto, e questo plafond lo farebbe sforare.
  const year = 5000 + test.info().parallelIndex * 1000 + Math.floor(Math.random() * 900);
  const fyName = uniq("ES");
  await call(req, "POST", "/api/v1/finance/fiscal-years", {
    name: fyName,
    start_date: `${year}-01-01`,
    end_date: `${year}-12-31`,
    envelope_cents: 100_000,
    status: "planning",
  });
  // Quattro richieste da 300 €: le prime tre stanno nel plafond, la quarta no.
  const unit = await call<{ id: string }>(req, "POST", "/api/v1/org/units", { name: "Clienti", kind: "department" });
  const keys: string[] = [];
  for (const n of ["Uno", "Due", "Tre", "Quattro"]) {
    const r = await call<{ id: string; key: string }>(req, "POST", "/api/v1/demand/requests", {
      title: uniq(`Richiesta ${n}`),
      description: "Serve a chi lavora con i clienti.",
      requesting_unit_id: unit.id,
    });
    await call(req, "PATCH", `/api/v1/demand/requests/${r.id}`, {
      estimate_low_cents: 30_000,
      estimate_high_cents: 30_000,
    });
    await call(req, "POST", `/api/v1/elements/${r.id}/transitions`, { to: "Inviata" });
    keys.push(r.key);
  }

  await login(page, "admin", org.slug);
  await page.goto("/campaigns");
  await expect(page.getByRole("heading", { name: "Campagne", level: 1 })).toBeVisible();
  await page.getByTestId("nuova-campagna").click();
  const form = page.getByTestId("form-nuova-campagna");
  await scegli(form.getByLabel("Esercizio"), new RegExp(fyName));
  const titolo = uniq("Campagna");
  await form.getByLabel("Titolo").fill(titolo);
  await form.getByRole("button", { name: "Crea la campagna" }).click();
  await expect(page.getByRole("heading", { name: titolo, level: 1 })).toBeVisible();
  await expect(page.getByTestId("stato-campagna")).toHaveText("In preparazione");
  const id = page.url().split("/campaigns/")[1];

  // Le richieste entrano nella campagna (dalla sezione Candidature si portano dentro anche tutte insieme).
  await call(req, "POST", `/api/v1/demand/campaigns/${id}/candidates`, { refs: keys });
  await page.reload();
  await page.getByTestId("apri-campagna").click();
  await expect(page.getByTestId("stato-campagna")).toHaveText("Aperta");

  // Il censimento: tre dentro, una oltre, la linea tra la terza e la quarta.
  await expect(page.getByTestId("riga-censimento")).toHaveCount(4);
  const esiti = await page
    .getByTestId("riga-censimento")
    .evaluateAll((rows) => rows.map((r) => r.getAttribute("data-inside")));
  expect(esiti).toEqual(["si", "si", "si", "no"]);
  await expect(page.getByTestId("linea-plafond")).toBeVisible();
  await expect(page.getByTestId("cifra-dentro")).toContainText("900 €");
  await expect(page.getByTestId("cifra-chiesto")).toContainText("1.200 €");
  await expect(page.getByTestId("cifra-resta")).toContainText("100 €");
  const righe = page.locator('[data-testid="censimento"] > li');
  await expect(righe.nth(3)).toHaveAttribute("data-testid", "linea-plafond");
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("censimento-1400.png"), fullPage: true });

  // A 375 px: lista a schede, niente scorrimento orizzontale.
  await page.setViewportSize({ width: 375, height: 900 });
  await expectNoHorizontalScroll(page);
  await expect(page.getByTestId("linea-plafond")).toBeVisible();
  await page.screenshot({ path: test.info().outputPath("censimento-375.png"), fullPage: true });
  await page.setViewportSize({ width: 1400, height: 900 });

  // Fasi e scadenze, candidature: si aprono senza errori.
  await page.getByTestId("scheda-fasi").click();
  await expect(page.getByTestId("linea-fasi").locator("li")).toHaveCount(4);
  await page.getByTestId("scheda-candidature").click();
  await expect(page.getByTestId("gruppi")).toBeVisible();

  // Chiusura: la baseline è la fotografia del censimento.
  // Il consolidamento è lontano: chi amministra chiude lo stesso, scrivendo perché.
  await page.getByTestId("chiudi-campagna").click();
  await page.getByLabel("Perché chiudi prima").fill("La seduta è già stata fatta");
  await page.getByTestId("conferma-chiusura").click();
  await expect(page.getByTestId("stato-campagna")).toHaveText("Chiusa");
  await page.getByTestId("scheda-baseline").click();
  const base = page.getByTestId("elenco-baseline").locator("li").first();
  await expect(base).toContainText("4 richieste, 3 dentro il budget");
  await base.getByRole("button", { name: "Vedi le righe" }).click();
  await expect(page.getByTestId("righe-baseline").locator("li")).toHaveCount(4);
  await page.setViewportSize({ width: 375, height: 900 });
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("baseline-375.png"), fullPage: true });

  const c = await call<{ status: string; baseline_id: string | null }>(req, "GET", `/api/v1/demand/campaigns/${id}`);
  expect(c.status).toBe("closed");
  expect(c.baseline_id).toBeTruthy();
  await req.dispose();
});

test("campagna: l'elenco mostra la fase corrente e la barra del plafond", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const year = 5000 + test.info().parallelIndex * 1000 + 950 + Math.floor(Math.random() * 40);
  const fy = await call<{ id: string }>(req, "POST", "/api/v1/finance/fiscal-years", {
    name: uniq("ES"),
    start_date: `${year}-01-01`,
    end_date: `${year}-12-31`,
    envelope_cents: 500_000,
    status: "planning",
  });
  const titolo = uniq("Campagna elenco");
  await call(req, "POST", "/api/v1/demand/campaigns", { fiscal_year_id: fy.id, title: titolo });
  await login(page, "admin");
  await page.goto("/campaigns");
  const riga = page.getByTestId("elenco-campagne").locator("li", { hasText: titolo });
  await expect(riga).toContainText("Raccolta idee");
  await expect(riga.getByTestId("barra-plafond")).toContainText("5 k€");
  await page.setViewportSize({ width: 375, height: 900 });
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("elenco-375.png"), fullPage: true });
  await req.dispose();
});
