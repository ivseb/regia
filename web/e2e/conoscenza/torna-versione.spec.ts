// «Torna a questa versione» (docs/torna-versione.md): un processo si riporta in bozza da una versione
// precedente (con «Cosa cambia» e la conferma se c'è già una bozza), una politica «Chi approva» torna a
// una versione precedente, le impostazioni senza versioni si ripristinano dal riquadro «Ultime modifiche
// qui» e dal registro.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, uniq } from "../fixtures";

type Info = {
  type: string;
  current: { phases: { description?: string }[] };
  versions: { number: number; status: string }[];
};

test("processo: «Riporta la vN in bozza» con Cosa cambia, conferma se c'è una bozza, poi si pubblica", async ({
  page,
  playwright,
  baseURL,
}) => {
  const adm = await apiAs(playwright, baseURL!, "admin");
  const proc = await call<{ type: string }>(adm.req, "GET", "/api/v1/processes/demand_standard");
  const nome = uniq("Processo da riportare");
  const key = nome.toLowerCase().replace(/[^a-z0-9]+/g, "_");
  await call(adm.req, "POST", "/api/v1/processes", { key, name: nome, type: proc.type, copy_from: "demand_standard" });
  await call(adm.req, "POST", `/api/v1/processes/${key}/publish`, { notes: "prima" });
  // La seconda versione: una fase descritta in modo diverso.
  const p1 = await call<Info>(adm.req, "GET", `/api/v1/processes/${key}`);
  const def = structuredClone(p1.current);
  def.phases[0].description = "Descrizione della seconda versione";
  await call(adm.req, "PUT", `/api/v1/processes/${key}/draft`, { definition: def, notes: "seconda" });
  await call(adm.req, "POST", `/api/v1/processes/${key}/publish`, { notes: "seconda" });

  await login(page, "admin");
  await page.goto(`/processi/${key}`);
  await page.getByTestId("riporta-v1").click();
  const pannello = page.getByTestId("riporta-versione");
  // «Cosa cambia» rispetto alla pubblicata, prima di toccare la bozza.
  await expect(pannello).toContainText("Cosa cambia rispetto alla v2 pubblicata");
  await expect(pannello.getByTestId("riporta-cambi").getByRole("listitem").first()).toBeVisible();
  await expect(page.getByTestId("riporta-sostituisce")).toHaveCount(0);
  await pannello.getByTestId("riporta-conferma").click();
  await expect(page.getByTestId("esito-ripristino")).toContainText("la v1 è nella bozza");
  await expect(page.getByText("Riportata la versione 1").first()).toBeVisible();
  const dopo = await call<Info>(adm.req, "GET", `/api/v1/processes/${key}`);
  expect(dopo.versions.find((v) => v.status === "draft")?.number).toBe(3);

  // Con una bozza aperta serve la conferma esplicita: il pulsante resta spento finché non si spunta.
  await page.getByTestId("riporta-v1").click();
  const secondo = page.getByTestId("riporta-versione");
  await expect(page.getByTestId("riporta-sostituisce")).toContainText("C'è già una bozza aperta (v3)");
  await expect(secondo.getByTestId("riporta-conferma")).toBeDisabled();
  await secondo.getByRole("checkbox", { name: "Ho capito: sostituisci la bozza aperta" }).check();
  await expect(secondo.getByTestId("riporta-conferma")).toBeEnabled();
  // Sul telefono niente scorrimento orizzontale.
  await page.setViewportSize({ width: 375, height: 800 });
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 1400, height: 900 });
  await secondo.getByTestId("riporta-conferma").click();
  await expect(page.getByTestId("esito-ripristino")).toBeVisible();

  // Si pubblica come sempre: la v3 è uguale alla v1.
  await call(adm.req, "POST", `/api/v1/processes/${key}/publish`, { notes: "come la prima" });
  const v1 = await call(adm.req, "GET", `/api/v1/processes/${key}/versions/1`);
  const v3 = await call(adm.req, "GET", `/api/v1/processes/${key}/versions/3`);
  expect(v3).toEqual(v1);
});

test("«Chi approva»: «Torna a questa versione» porta le regole nella modifica e salva una versione nuova", async ({
  page,
  playwright,
  baseURL,
}) => {
  const adm = await apiAs(playwright, baseURL!, "admin");
  const lista = await call<{ items: { id: string; area: string }[] }>(adm.req, "GET", "/api/v1/approval-policies");
  const id = lista.items.find((p) => p.area === "budget")!.id;
  type Det = { version: number; rules: { outcomes: unknown; rules: { when: { amount_lte?: number } }[] } };
  const url = `/api/v1/approval-policies/${id}`;
  const d0 = await call<Det>(adm.req, "GET", url);
  const originale = structuredClone(d0.rules);
  const nuove = structuredClone(d0.rules);
  const prima = nuove.rules.find((r) => r.when.amount_lte != null)!;
  prima.when.amount_lte = prima.when.amount_lte! + 100_000;
  const d1 = await call<Det>(adm.req, "PUT", url, { version: d0.version, rules: nuove });
  try {
    await login(page, "admin");
    await page.goto("/finanza?tab=struttura");
    const budget = page.getByRole("region", { name: "Budget", exact: true });
    await budget.getByTestId("chi-approva-dettagli").locator("summary").first().click();
    await budget.getByTestId("chi-approva-storico").locator("summary").click();
    // La versione in vigore non ha il pulsante; quella di prima sì.
    await expect(budget.getByTestId(`chi-approva-torna-v${d1.version}`)).toHaveCount(0);
    await budget.getByTestId(`chi-approva-torna-v${d0.version}`).click();
    await expect(budget.getByTestId("chi-approva-ripristino")).toContainText(`versione ${d0.version}`);
    const cambia = budget.getByTestId("chi-approva-cambia");
    await expect(cambia.getByRole("listitem").first()).toBeVisible();
    await cambia.getByRole("button", { name: "Pubblica" }).click();
    await expect(page.getByTestId("esito-ripristino")).toBeVisible();
    // Versione nuova, regole di prima; lo storico resta intero.
    const d2 = await call<Det>(adm.req, "GET", url);
    expect(d2.version).toBe(d1.version + 1);
    expect(d2.rules.rules).toEqual(originale.rules);
    const storia = await call<{ items: { version: number }[] }>(adm.req, "GET", `${url}/history`);
    expect(storia.items.length).toBeGreaterThanOrEqual(d2.version);
  } finally {
    const ora = await call<Det>(adm.req, "GET", url);
    if (JSON.stringify(ora.rules.rules) !== JSON.stringify(originale.rules))
      await call(adm.req, "PUT", url, { version: ora.version, rules: originale });
  }
});

test("SLA delle vulnerabilità: «Ripristina questi valori» dal riquadro e dal registro", async ({
  page,
  playwright,
  baseURL,
}) => {
  const adm = await apiAs(playwright, baseURL!, "admin");
  type Pol = { matrix: Record<string, Record<string, number | null>> };
  const leggi = async () => (await call<{ policy: Pol }>(adm.req, "GET", "/api/v1/devsecops/vuln/config")).policy;
  const scrivi = async (giorni: number) => {
    const p = await leggi();
    p.matrix.critical.high = giorni;
    await call(adm.req, "PUT", "/api/v1/devsecops/vuln/config/policy", p);
  };
  const originale = (await leggi()).matrix.critical.high;
  try {
    await login(page, "admin");
    const riquadro = page.getByTestId("ultime-modifiche");
    // Il riquadro elenca le modifiche di tutta l'area DevSecOps: in parallelo la prima riga può
    // essere di un altro test. La nostra è la più recente della politica delle vulnerabilità.
    const riga = riquadro.locator("li").filter({ hasText: "Politica delle vulnerabilità modificata" }).first();
    // Sono solo cinque: se le modifiche degli altri test la spingono fuori, si rifà.
    await expect(async () => {
      await scrivi(31);
      await scrivi(32);
      await page.goto("/configurazione/vulnerabilita?scheda=storico");
      await expect(riga.getByTestId("ripristina-valori")).toBeVisible({ timeout: 4_000 });
    }).toPass({ timeout: 30_000 });
    await riga.getByTestId("ripristina-valori").click();
    const pannello = riga.getByTestId("ripristino-pannello");
    const riga0 = pannello.getByTestId("ripristino-cambi").locator("tbody tr");
    await expect(riga0).toHaveCount(1);
    await expect(riga0.first()).toContainText("Giorni per correggere");
    await expect(riga0.first()).toContainText("32");
    await expect(riga0.first()).toContainText("31");
    await expect(pannello.getByTestId("ripristino-altre")).toHaveCount(0);
    // Sul telefono la tabella non fa scorrere la pagina.
    await page.setViewportSize({ width: 375, height: 800 });
    await expectNoHorizontalScroll(page);
    await page.setViewportSize({ width: 1400, height: 900 });
    await pannello.getByTestId("ripristina-conferma").click();
    await expect(riquadro.getByTestId("esito-ripristino")).toContainText("i valori sono tornati quelli di prima");
    expect((await leggi()).matrix.critical.high).toBe(31);

    // Dal registro: la modifica di prima ha il pulsante, con l'avviso delle modifiche venute dopo.
    await page.goto("/configurazione/audit?area=devsecops");
    const righe = page.locator("ol > li").filter({ hasText: "Ripristino della modifica n." });
    await expect(righe.first()).toBeVisible();
    // Il terzo evento (il più vecchio dei nostri) ha dopo di sé la modifica successiva e il ripristino.
    await page.getByTestId("ripristina-valori").nth(2).click();
    await expect(page.getByTestId("ripristino-altre")).toContainText("ce ne sono state altre");
    await page.getByTestId("ripristino-pannello").getByRole("button", { name: "Annulla" }).click();
    await expect(page.getByTestId("ripristino-pannello")).toHaveCount(0);
  } finally {
    await scrivi(originale ?? 7);
  }
});
