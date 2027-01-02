// Chi parte dalla schermata dove arriva trova il passo successivo.
// Le regole di «Cosa succede dopo» e i voti proposti si leggono a parole (i codici in un dettaglio per esperti);
// dalla sintesi «Coinvolgi un team» apre l'analisi sul modulo con le etichette; il passaggio fermo per le stime
// dice quale team deve stimare e si sollecita; il budget proposto parte dalla stima e dice chi decide; dalla
// graduatoria si arriva ai semafori dei progetti; sulla richiesta con progetto la scheda è «Impatti nel tempo»;
// il work package del fornitore dice di sceglierlo; il richiedente legge le notifiche a modo suo; sotto i
// commenti un aiuto comprensibile; il team lead dei dati demo scrive i commenti.
import { test, expect, type APIRequestContext } from "@playwright/test";
import { advance, apiAs, openSection, call, login, newRequest, scegli, uniq } from "../fixtures";

type Notif = { kind: string; element_key: string; payload: Record<string, unknown> };

test("demand manager: le regole di «Cosa succede dopo» e i voti proposti si leggono con i nomi dei dati", async ({
  page,
  playwright,
  baseURL,
}) => {
  const rq = await apiAs(playwright, baseURL!, "richiedente");
  const { id, key } = await newRequest(rq.req, uniq("Archiviazione delle PEC"));
  await rq.req.dispose();
  const dm = await apiAs(playwright, baseURL!, "dm");
  await advance(dm.req, id, "Triage");

  await login(page, "dm");
  await page.goto(`/e/${key}`);
  // Le regole che scattano stanno chiuse, dentro «Cosa succede dopo» chiuso: si aprono dal titolo.
  await openSection(page, "Cosa succede dopo");
  const regole = page.getByTestId("regole-che-scattano").first();
  await expect(regole).not.toHaveAttribute("open", "");
  await regole.locator("summary").first().click();
  // Le condizioni delle regole: i nomi dei dati, non i codici.
  await expect(page.getByText(/Motivazione principale è normativo/).first()).toBeVisible();
  await expect(page.getByText(/Classificazione dei dati è dati personali/).first()).toBeVisible();
  await expect(page.getByText(/se driver: normativo/)).toHaveCount(0);
  // I codici restano, chiusi, per chi configura i processi.
  const expert = page.getByTestId("regole-per-esperti").first();
  await expect(expert.getByText(/driver: normativo/)).toBeHidden();
  await expert.getByText("Come sono scritte le regole").click();
  await expect(expert.getByText(/driver: normativo/)).toBeVisible();

  // In Valutazione il demand manager vota: il voto proposto dice il perché a parole.
  await advance(dm.req, id, "Valutazione");
  await dm.req.dispose();
  await page.goto(`/e/${key}?tab=details`);
  const ev = page.getByRole("region", { name: "Valutazione" });
  await ev.getByRole("button", { name: "Valuta", exact: true }).click();
  await expect(ev.getByText(/proposto \d+ perché /).first()).toBeVisible();
  await expect(ev.getByText(/da «(obbligatoria|importo):/)).toHaveCount(0);
});

test("demand manager: dalla sintesi «Coinvolgi un team» apre l'analisi sul modulo; il passaggio fermo dice chi deve stimare e si sollecita", async ({
  page,
  playwright,
  baseURL,
}) => {
  const rq = await apiAs(playwright, baseURL!, "richiedente");
  const { id, key } = await newRequest(rq.req, uniq("Pagamenti ricorrenti"));
  await rq.req.dispose();
  const dm = await apiAs(playwright, baseURL!, "dm");
  await advance(dm.req, id, "Triage", "Valutazione");
  await call(dm.req, "PATCH", `/api/v1/demand/requests/${id}`, {
    estimate_low_cents: 1_000_000,
    estimate_high_cents: 2_000_000,
  });
  await dm.req.dispose();

  await login(page, "dm");
  await page.goto(`/e/${key}`);
  await page.getByRole("button", { name: "Coinvolgi un team: aggiungi un impatto" }).click();

  // L'analisi si apre con il modulo del nuovo impatto: le etichette dicono cosa scegliere.
  await expect(page.getByRole("tab", { name: "Analisi" })).toHaveAttribute("aria-selected", "true");
  const panel = page.getByRole("tabpanel", { name: "Analisi" });
  await expect(panel.getByText("Applicazione", { exact: true })).toBeVisible();
  await expect(panel.getByText("Tipo di modifica", { exact: true })).toBeVisible();
  await scegli(panel.getByRole("combobox", { name: "Applicazione" }), "Modulo pagamenti", {
    cerca: "Modulo pagamenti",
  });
  await panel.getByRole("button", { name: "Apri impatto" }).click();
  const row = panel.getByRole("row", { name: /Modulo pagamenti/ });
  await expect(row).toBeVisible();
  const impactKey = (await row.getByRole("link").first().innerText()).trim();

  // Il passaggio è fermo per la stima: chi deve darla, e «Sollecita».
  const next = page.getByRole("button", { name: "Passa alla prioritizzazione" });
  await expect(next).toBeDisabled();
  const awaited = page.getByTestId("stime-attese").first();
  await expect(awaited).toContainText(/Stima di Modulo pagamenti attesa dal team Payments/);
  await awaited.getByRole("button", { name: /Sollecita la stima di Modulo pagamenti/ }).click();
  await expect(awaited.getByRole("status")).toContainText("Sollecito mandato a");

  // Il referente riceve l'avviso sull'impatto.
  const { items } = await call<{ items: { key: string; who: string; nudged: boolean }[] }>(
    page.request,
    "GET",
    `/api/v1/elements/${key}/estimates-awaited`,
  );
  const it = items.find((x) => x.key === impactKey)!;
  expect(it.nudged).toBe(true);
  // Un secondo sollecito nello stesso giorno non avvisa di nuovo.
  const again = await call<{ sent: number; already: boolean }>(
    page.request,
    "POST",
    `/api/v1/elements/${key}/estimates-awaited/${impactKey}/nudge`,
  );
  expect(again.already).toBe(true);
});

/** Esercizio aperto in una fascia di anni tutta sua e una richiesta stimata 20-30 k€ di competenza del suo periodo. */
async function budgetSetup(req: APIRequestContext, admin: APIRequestContext) {
  const year = 7400 + test.info().parallelIndex * 200 + Math.floor(Math.random() * 200);
  const fy = await call<{ id: string }>(req, "POST", "/api/v1/finance/fiscal-years", {
    name: uniq("ES stima"),
    start_date: `${year}-01-01`,
    end_date: `${year}-12-31`,
    envelope_cents: 50_000_000,
  });
  const { items } = await call<{ items: { id: string; status: string }[] }>(
    req,
    "GET",
    `/api/v1/budget/periods?fiscal_year_id=${fy.id}`,
  );
  if (items[0].status === "planning") await call(req, "POST", `/api/v1/budget/periods/${items[0].id}/open`);
  const r = await newRequest(admin, uniq("Richiesta stimata"));
  await call(admin, "PATCH", `/api/v1/demand/requests/${r.id}`, {
    budget_period_id: items[0].id,
    estimate_low_cents: 2_000_000,
    estimate_high_cents: 3_000_000,
  });
  return r;
}

test("finanza: il budget proposto parte dalla stima della richiesta e dopo l'invio dice chi decide", async ({
  page,
  playwright,
  baseURL,
}) => {
  const fin = await apiAs(playwright, baseURL!, "finanza");
  const admin = await apiAs(playwright, baseURL!, "admin");
  const r = await budgetSetup(fin.req, admin.req);
  await admin.req.dispose();

  await login(page, "finanza");
  await page.goto(`/finance?tab=budget&request=${r.key}`);
  const form = page.getByTestId("nuovo-budget");
  await expect(form).toBeVisible();
  await expect(form.getByTestId("budget-stima")).toContainText("Stima della richiesta: 20–30 k€");
  await expect(form.getByLabel(/^Importo/)).toHaveValue("30.000");
  await form.getByRole("button", { name: "Crea e invia in approvazione" }).click();
  await expect(form).toHaveCount(0);

  const { items } = await call<{ items: { status: string; total_cents: number }[] }>(
    fin.req,
    "GET",
    `/api/v1/finance/budgets?element=${r.key}&all=true`,
  );
  expect(items[0].total_cents).toBe(3_000_000);
  if (items[0].status === "submitted") {
    await expect(page.getByTestId("budget-chi-decide")).toContainText(/In approvazione: decide .+/);
    await expect(page.getByText(/motore delle approvazioni/)).toHaveCount(0);
  }
  await fin.req.dispose();
});

test("PMO: dal portafoglio (anche dal vecchio indirizzo) «Stato dei progetti» porta ai semafori", async ({ page }) => {
  await login(page, "pmo");
  await page.goto("/ranking");
  await page.getByTestId("stato-progetti").click();
  await expect(page).toHaveURL(/\/projects#rag$/);
  await expect(page.getByRole("tab", { name: "Semafori" })).toHaveAttribute("aria-selected", "true");
  await expect(page.getByTestId("mappa-semafori")).toBeVisible();
});

test("richiesta con progetto: la scheda è «Impatti nel tempo» e porta al piano del progetto", async ({ page }) => {
  await login(page, "dm");
  await page.goto("/e/DEM-3?tab=plan");
  await expect(page.getByRole("tab", { name: "Impatti nel tempo" })).toHaveAttribute("aria-selected", "true");
  await expect(page.getByRole("tab", { name: "Piano", exact: true })).toHaveCount(0);
  const banner = page.getByTestId("progetto-della-richiesta");
  await expect(banner.getByRole("link", { name: "Apri il piano del progetto" })).toBeVisible();
  await banner.getByRole("link", { name: "Apri il piano del progetto" }).click();
  await expect(page).toHaveURL(/\/e\/PRJ-\d+\?tab=plan/);
  await expect(page.getByRole("tab", { name: "Piano", exact: true })).toHaveAttribute("aria-selected", "true");
});

test("PM: il work package affidato a un fornitore dice di sceglierlo, e il contratto si chiama «Contratto»", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Commessa firma"),
    template: "contract",
    no_phases: true,
  });
  const wp = await call<{ key: string }>(req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: "Firma remota",
    delivery_mode: "supplier",
    estimate_effort_days: 5,
    start: "2032-03-01",
    end: "2032-03-19",
  });
  await req.dispose();

  await login(page, "admin");
  await page.goto(`/e/${wp.key}?tab=details`);
  const choose = page.getByTestId("scegli-fornitore");
  await expect(choose).toContainText("Scegli il fornitore per coinvolgerlo");
  await choose.getByRole("button", { name: "Scegli il fornitore" }).click();
  await expect(page.locator('[data-rimedio="supplier"]')).toBeInViewport();
  await expect(page.getByText("Contratto dal registro ICT")).toHaveCount(0);
});

test("richiedente: le notifiche parlano della sua richiesta e propongono solo le preferenze utili", async ({
  page,
  playwright,
  baseURL,
}) => {
  const rq = await apiAs(playwright, baseURL!, "richiedente");
  const { id, key } = await newRequest(rq.req, uniq("Badge per i visitatori"));
  await rq.req.dispose();
  const dm = await apiAs(playwright, baseURL!, "dm");
  await advance(dm.req, id, "Bozza");
  await dm.req.dispose();

  await login(page, "richiedente");
  await page.goto("/notifications");
  await expect(page.getByRole("heading", { name: "Le tue notifiche", level: 1 })).toBeVisible();
  await expect(page.getByText(`${key} è tornata da te`).first()).toBeVisible();
  // Preferenze, nel profilo: niente vulnerabilità, revisioni degli accessi o audit; «audit» non resta mai senza nome.
  await page.getByRole("link", { name: "Preferenze", exact: true }).click();
  const prefs = page.getByTestId("profile-notifications");
  for (const group of ["Aspettano me", "Per conoscenza"])
    await prefs.getByRole("button", { name: new RegExp(`^${group}: `) }).click();
  await expect(prefs.getByText("Nuovi commenti", { exact: true })).toBeVisible();
  await expect(prefs.getByText(/vulnerabilit/i)).toHaveCount(0);
  await expect(prefs.getByText("audit", { exact: true })).toHaveCount(0);
  await page.goBack();
  // «Torna alle tue richieste» porta al portale, non a «Da fare».
  await page.getByRole("link", { name: "Torna alle tue richieste" }).click();
  await expect(page).toHaveURL(/\/portal$/);
  const ns = await call<{ items: Notif[] }>(page.request, "GET", "/api/v1/notifications");
  const back = ns.items.find((n) => n.kind === "phase" && n.element_key === key);
  expect(back?.payload.to_first).toBe(true);
});

test("sotto i commenti un aiuto comprensibile; il team lead dei dati demo scrive sui suoi epic", async ({
  page,
  playwright,
  baseURL,
}) => {
  const lead = await apiAs(playwright, baseURL!, "lead");
  const { items } = await call<{ items: { key: string }[] }>(
    lead.req,
    "GET",
    `/api/v1/elements?q=${encodeURIComponent("tipo: epic")}&limit=1`,
  );
  await lead.req.dispose();
  expect(items.length).toBeGreaterThan(0);

  await login(page, "lead");
  await page.goto(`/e/${items[0].key}?tab=activity`);
  await expect(page.getByText("Puoi leggere i commenti, ma non hai il permesso di scriverne")).toHaveCount(0);
  await expect(page.getByText(/Puoi incollare link, fare elenchi con «-» e citare qualcuno con @/)).toBeVisible();
  await expect(page.getByText("**grassetto**", { exact: false })).toHaveCount(0);
});
