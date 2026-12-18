// Rischi e norme (simulazione «Voltaria»): la scelta «A quali norme è soggetta l'organizzazione»
// (DORA sì o no) con le etichette che ne dipendono, la conferma con nota nei passaggi del rischio,
// i testi e i numeri dell'incidente e la chiusura dell'incidente dalla rilevazione al postmortem.
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login, uniq } from "../fixtures";

const SHOTS = "test-results/schermate/voltaria-e";
const MOBILE = { width: 375, height: 812 };
const DESKTOP = { width: 1400, height: 900 };

async function shots(page: Page, name: string) {
  for (const [tag, size] of [
    ["1400", DESKTOP],
    ["375", MOBILE],
  ] as const) {
    await page.setViewportSize(size);
    await page.screenshot({ path: `${SHOTS}/${name}-${tag}.png`, fullPage: false });
  }
  await page.setViewportSize(DESKTOP);
}

test.describe("Norme dell'organizzazione", () => {
  test.describe.configure({ mode: "serial" });
  let TENANT = "";

  test.beforeAll(async ({ playwright, baseURL }) => {
    const { req: platform } = await apiAs(playwright, baseURL!, "admin");
    const slug = `norme-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
    await createTenant(platform, "Org norme " + slug, slug);
    await platform.dispose();
    TENANT = slug;
    const { req } = await apiAs(playwright, baseURL!, "admin", slug);
    await call(req, "PUT", "/api/v1/tenant/modules", { modules: { architecture: true, grc: true } });
    await call(req, "POST", "/api/v1/architecture/applications/import", {
      csv: "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\nPAY;Modulo pagamenti;alta;sì;finanziari;Payments;Pagamenti\n",
    });
  });

  test("DORA si accende e si spegne dalla configurazione e cambia le etichette", async ({
    page,
    playwright,
    baseURL,
  }) => {
    const { req } = await apiAs(playwright, baseURL!, "admin", TENANT);
    await login(page, "admin", TENANT);
    // Un'organizzazione nuova parte con lo schema DORA attivo: la norma vale.
    expect((await call<{ dora: boolean }>(req, "GET", "/api/v1/regulations")).dora).toBe(true);
    await page.goto("/risks?tab=configurazione");
    const sez = page.getByRole("region", { name: "A quali norme è soggetta l'organizzazione" });
    await expect(sez).toBeVisible();
    const dora = sez.getByRole("checkbox");
    await expect(dora).toBeChecked();
    await shots(page, "norme-config");

    await page.goto("/risks?tab=incidenti");
    await page
      .getByRole("button", { name: /Segnala|Nuovo|Apri/ })
      .first()
      .click();
    await expect(page.getByText("DORA", { exact: true }).first()).toBeVisible();

    // Si spegne: resta «Funzione critica», senza il nome della norma, e lo schema DORA si disattiva.
    await page.goto("/risks?tab=configurazione");
    await sez.getByRole("checkbox").uncheck();
    await sez.getByRole("button", { name: "Salva la scelta" }).click();
    await expect(sez.getByText("Scelta salvata.")).toBeVisible();
    expect((await call<{ dora: boolean }>(req, "GET", "/api/v1/regulations")).dora).toBe(false);
    const schemes = await call<{ schemes: { key: string; active: boolean }[] }>(req, "GET", "/api/v1/risk-config");
    expect(schemes.schemes.find((s) => s.key === "dora")?.active).toBe(false);
    await shots(page, "norme-config-spenta");

    await page.goto("/risks?tab=incidenti");
    await page
      .getByRole("button", { name: /Segnala|Nuovo|Apri/ })
      .first()
      .click();
    await expect(page.getByText("Funzione critica", { exact: true }).first()).toBeVisible();
    await expect(page.getByText("DORA", { exact: true })).toHaveCount(0);
    // La scheda del registro delle entità DORA sparisce dalle schede.
    await expect(page.getByRole("tab", { name: "Entità del gruppo" })).toHaveCount(0);
    await shots(page, "norme-incidente-spenta");

    // La mappa dell'architettura usa la stessa scelta.
    await page.goto("/architecture/map");
    await expect(page.getByText("solo funzioni critiche", { exact: true })).toBeVisible();
    await expect(page.getByText("(DORA)")).toHaveCount(0);
    await shots(page, "norme-mappa-spenta");
    await expectNoHorizontalScroll(page);
  });
});

test("rischio: «Valutato» e «In trattamento» chiedono conferma, con nota facoltativa", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "rischi");
  const titolo = uniq("Rischio da confermare");
  const r = await call<{ key: string; element: { id: string } }>(req, "POST", "/api/v1/risks", {
    title: titolo,
    description: "Creato dai test end-to-end.",
    inherent_likelihood: 3,
    inherent_impact: 4,
  });
  await login(page, "rischi");
  await page.goto(`/e/${r.key}`);
  await page.getByRole("button", { name: "Valuta", exact: true }).click();
  // Non passa da solo: serve la conferma in pagina.
  const conferma = page.getByTestId("conferma-rischio");
  await expect(conferma).toContainText("Segnare il rischio come valutato?");
  expect((await call<{ element: { state: string } }>(req, "GET", `/api/v1/elements/${r.key}`)).element.state).toBe(
    "Identificato",
  );
  await shots(page, "rischio-conferma");
  // Annulla: lo stato non cambia.
  await page.getByRole("button", { name: "Annulla" }).click();
  await expect(conferma).toHaveCount(0);
  expect((await call<{ element: { state: string } }>(req, "GET", `/api/v1/elements/${r.key}`)).element.state).toBe(
    "Identificato",
  );
  // Conferma senza nota (è facoltativa).
  await page.getByRole("button", { name: "Valuta", exact: true }).click();
  await page.getByRole("button", { name: "Conferma", exact: true }).click();
  await expect(conferma).toHaveCount(0);
  await expect
    .poll(
      async () => (await call<{ element: { state: string } }>(req, "GET", `/api/v1/elements/${r.key}`)).element.state,
    )
    .toBe("Valutato");
});

test("incidente: testi e numeri nella lingua, il riquadro della risoluzione non resta nelle fasi dopo", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "incidenti");
  const inc = await call<{ key: string; element: { id: string } }>(req, "POST", "/api/v1/incidents", {
    title: uniq("Numeri incidente"),
    description: "Creato dai test end-to-end.",
    detected_at: new Date(Date.now() - 177.6 * 3_600_000).toISOString(),
    clients_affected: 4200000,
    downtime_minutes: 4200,
    cause: "system",
  });
  await call(req, "POST", `/api/v1/elements/${inc.element.id}/transitions`, { to: "Classificato" });
  await call(req, "PATCH", `/api/v1/incidents/${inc.key}`, {
    resolved_at: new Date(Date.now() - 3_600_000).toISOString(),
  });
  await login(page, "incidenti");
  await page.goto(`/e/${inc.key}`);
  const impatto = page.getByRole("region", { name: "Impatto" });
  // Separatore delle migliaia e virgola decimale come in italiano.
  await expect(impatto).toContainText("4.200.000");
  await expect(impatto).toContainText("fermo 4.200 min");
  await expect(impatto).toContainText(/17\d,\d ore/);
  // Nella fase «Risolto» la banda non dice «ma l'incidente è ancora in fase Risolto».
  await call(req, "PATCH", `/api/v1/incidents/${inc.key}`, {
    resolved_at: new Date(Date.now() - 3 * 86_400_000).toISOString(),
  });
  await page.reload();
  await expect(page.getByText("ancora in fase «Risolto»")).toHaveCount(0);
});

test("incidente: dalla rilevazione alla chiusura, ogni fase dice cosa manca", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "incidenti");
  const inc = await call<{ key: string; element: { id: string } }>(req, "POST", "/api/v1/incidents", {
    title: uniq("Chiusura completa"),
    description: "Creato dai test end-to-end.",
    detected_at: new Date(Date.now() - 2 * 3_600_000).toISOString(),
    clients_affected: 180000,
    clients_affected_pct: 14,
    downtime_minutes: 190,
    economic_impact_cents: 21000000,
    cause: "system",
  });
  const state = async () =>
    (await call<{ element: { state: string } }>(req, "GET", `/api/v1/elements/${inc.key}`)).element.state;
  const bar = () => page.locator("main").getByRole("button");
  await login(page, "incidenti");
  await page.goto(`/e/${inc.key}`);

  // Rilevato: si può solo classificare (o annullare, con motivo).
  await expect(page.getByRole("button", { name: "Classifica", exact: true })).toBeEnabled();
  await page.getByRole("button", { name: "Classifica", exact: true }).click();
  await expect.poll(state).toBe("Classificato");
  await shots(page, "incidente-classificato");

  // Classificato: la notifica da inviare è in vista, e si può prendere in carico.
  await expect(page.getByLabel("Da fare sull'incidente").getByText("Prossima notifica")).toBeVisible();
  await page.getByRole("button", { name: "Prendi in carico", exact: true }).click();
  await expect.poll(state).toBe("In gestione");

  // In gestione → Risolto: il riquadro della risoluzione non compare.
  await page.getByRole("button", { name: "Segna come risolto", exact: true }).click();
  await expect.poll(state).toBe("Risolto");
  await expect(page.getByRole("status", { name: "Fase dopo la risoluzione" })).toHaveCount(0);
  // Grave: «Chiudi senza postmortem» non c'è; resta il postmortem.
  await expect(page.getByRole("button", { name: "Chiudi senza postmortem" })).toHaveCount(0);
  await page.getByRole("button", { name: "Avvia il postmortem", exact: true }).click();
  await expect.poll(state).toBe("Postmortem");
  // I dati dell'incidente si rileggono col cambio di fase: la data di risoluzione è comparsa.
  await expect(page.getByRole("region", { name: "Impatto" })).toContainText(/Risolto\d{2}\/\d{2}\/\d{4}/);

  // Postmortem: «Chiudi» è bloccato e dice perché: postmortem e notifiche.
  const chiudi = page.getByRole("button", { name: "Chiudi", exact: true });
  await expect(chiudi).toBeDisabled();
  const motivi = page.locator("main").getByText("compila il postmortem").first();
  await expect(motivi).toBeVisible();
  await expect(
    page
      .locator("main")
      .getByText(/notifications normative non ancora inviate/)
      .first(),
  ).toBeVisible();
  // Il rimedio porta dove si rimedia (postmortem e notifiche), non a «Compila il campo».
  await expect(page.getByRole("button", { name: "Compila il campo" })).toHaveCount(0);
  await expect(page.locator("main").getByRole("button", { name: "Compila il postmortem" })).toBeVisible();
  await expect(page.locator("main").getByRole("button", { name: "Apri le notifiche" })).toBeVisible();
  await shots(page, "incidente-postmortem-bloccato");
  await page.locator("main").getByRole("button", { name: "Compila il postmortem" }).click();
  await expect(page.getByRole("region", { name: "Postmortem" })).toBeInViewport();

  // Compila il postmortem dalla pagina: resta solo il motivo delle notifiche.
  await page.getByRole("region", { name: "Postmortem" }).getByRole("button", { name: "Compila" }).click();
  await page.getByLabel("Riepilogo").fill("Il servizio è stato fermo per un guasto al database.");
  await page.getByLabel("Causa principale").fill("Aggiornamento senza prova di carico.");
  await page.getByLabel("Lezioni apprese").fill("Prova di carico prima di ogni aggiornamento.");
  await page.getByRole("region", { name: "Postmortem" }).getByRole("button", { name: "Salva" }).click();
  await expect(page.getByText("compila il postmortem")).toHaveCount(0);
  await expect(chiudi).toBeDisabled();
  await expect(
    page
      .locator("main")
      .getByText(/notifications normative non ancora inviate/)
      .first(),
  ).toBeVisible();

  // Le notifiche si dichiarano non dovute (con motivo): «Chiudi» si sblocca e l'incidente si chiude.
  const view = await call<{ notifications: { id: string; status: string }[] }>(
    req,
    "GET",
    `/api/v1/incidents/${inc.key}`,
  );
  for (const n of view.notifications.filter((x) => ["open", "overdue", "pending", "draft"].includes(x.status))) {
    await call(req, "POST", `/api/v1/regulatory-notifications/${n.id}/not-required`, {
      note: "Prova end-to-end: non dovuta.",
    });
  }
  await page.reload();
  await expect(chiudi).toBeEnabled();
  await chiudi.click();
  await expect.poll(state).toBe("Chiuso");
  await expect(bar().filter({ hasText: "Riapri l'incidente" })).toBeVisible();
  await shots(page, "incidente-chiuso");
});
