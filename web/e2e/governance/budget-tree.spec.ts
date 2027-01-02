// Budget gerarchico, interfaccia: organizzazione, divisione tra le aree, visibilità per sottoalbero, chiusura guidata,
// graduatoria per area, un caso a 375 px e una pagina in inglese.
import { test, expect, type APIRequestContext, type PlaywrightWorkerArgs } from "@playwright/test";
import {
  apiAs,
  call,
  expectNoHorizontalScroll,
  login,
  memberId,
  newRequest,
  scegli,
  showAllTodo,
  uniq,
} from "../fixtures";

type Setup = {
  fyName: string;
  periodId: string;
  rootId: string;
  area: { id: string; name: string };
  rep: { id: string; name: string };
  repNodeId?: string;
  areaNodeId: string;
};

// Gli esercizi non possono sovrapporsi e i processi dei test condividono il server: ogni processo (parallelIndex)
// pesca da una fascia di mille anni tutta sua, lontana dall'anno corrente, e non ripete mai un anno.
const usedYears = new Set<number>();
function freshYear(late = false) {
  const slot = test.info().parallelIndex;
  const base = late ? 9900 : 3000 + slot * 1000;
  const span = late ? 90 : 1000;
  let y: number;
  do y = base + Math.floor(Math.random() * span);
  while (usedYears.has(y));
  usedYears.add(y);
  return y;
}

/** Esercizio nuovo (con plafond di 1.000.000 €), un'area e un reparto, con Paolo Riva responsabile del reparto. */
async function setup(
  req: APIRequestContext,
  opts: { repAmount?: number; manager?: string; late?: boolean } = {},
): Promise<Setup> {
  const areaName = uniq("Area");
  const repName = uniq("Reparto");
  const area = await call<{ id: string }>(req, "POST", "/api/v1/org/units", { name: areaName, kind: "division" });
  const rep = await call<{ id: string }>(req, "POST", "/api/v1/org/units", {
    name: repName,
    kind: "department",
    parent_id: area.id,
  });
  const lead = await memberId(req, opts.manager ?? "Paolo Riva");
  await call(req, "PUT", `/api/v1/org/units/${rep.id}/members/${lead}`, { role: "manager" });
  const fyName = uniq("ES");
  const YEAR = freshYear(opts.late);
  const fy = await call<{ id: string }>(req, "POST", "/api/v1/finance/fiscal-years", {
    name: fyName,
    start_date: `${YEAR}-01-01`,
    end_date: `${YEAR}-12-31`,
    envelope_cents: 100_000_000,
  });
  const { items } = await call<{ items: { id: string; root_id: string | null; status: string }[] }>(
    req,
    "GET",
    `/api/v1/budget/periods?fiscal_year_id=${fy.id}`,
  );
  const period = items[0];
  if (period.status === "planning") await call(req, "POST", `/api/v1/budget/periods/${period.id}/open`);
  const areaNode = await call<{ id: string }>(req, "POST", "/api/v1/budget/allocations", {
    period_id: period.id,
    parent_id: period.root_id,
    org_unit_id: area.id,
    amount_cents: 40_000_000,
  });
  const out: Setup = {
    fyName,
    periodId: period.id,
    rootId: period.root_id!,
    area: { id: area.id, name: areaName },
    rep: { id: rep.id, name: repName },
    areaNodeId: areaNode.id,
  };
  if (opts.repAmount) {
    const n = await call<{ id: string }>(req, "POST", "/api/v1/budget/allocations", {
      period_id: period.id,
      parent_id: areaNode.id,
      org_unit_id: rep.id,
      amount_cents: opts.repAmount,
    });
    out.repNodeId = n.id;
  }
  return out;
}

async function admin(playwright: PlaywrightWorkerArgs["playwright"], baseURL: string) {
  return (await apiAs(playwright, baseURL, "admin")).req;
}

test("organigramma: crea una divisione e un reparto, sposta, e nomina una persona responsabile", async ({ page }) => {
  await login(page, "admin");
  const area = uniq("Area");
  const area2 = uniq("Area");
  const rep = uniq("Reparto");
  const card = (name: string) => page.locator(`[data-unit="${name}"]`);
  const panel = (name: string) => page.getByRole("region", { name, exact: true });
  await page.goto("/settings/organization");
  await expect(page.getByRole("heading", { name: "Organigramma", level: 1 })).toBeVisible();

  // Due divisioni: dopo averle create si apre la loro scheda.
  for (const name of [area, area2]) {
    await page.getByRole("button", { name: "Aggiungi reparto" }).click();
    const form = page.getByRole("region", { name: "Aggiungi reparto" });
    await form.getByLabel("Nome", { exact: true }).fill(name);
    await form.getByLabel("Codice centro di costo").fill(`CC-${Math.floor(Math.random() * 1e7)}`);
    await form.getByRole("button", { name: "Aggiungi", exact: true }).click();
    await expect(panel(name)).toBeVisible();
    await panel(name).getByRole("button", { name: "Chiudi" }).click();
    await expect(card(name)).toContainText("Responsabile da assegnare");
  }

  // Il reparto sotto la prima.
  await card(area).click();
  await panel(area).getByRole("button", { name: "Aggiungi sotto" }).click();
  await panel(area).getByLabel("Nome", { exact: true }).fill(rep);
  await panel(area).getByRole("button", { name: "Aggiungi", exact: true }).click();
  await expect(panel(rep).getByRole("navigation", { name: "Sotto a" })).toContainText(area);

  // Una persona responsabile del reparto: il riquadro dice subito chi lo guida.
  await scegli(panel(rep).getByRole("combobox", { name: "Persona", exact: true }), "Paolo Riva", { cerca: "Paolo" });
  await scegli(panel(rep).getByRole("combobox", { name: "Ruolo", exact: true }), "Responsabile");
  await panel(rep).getByRole("button", { name: "Aggiungi la persona" }).click();
  await expect(card(rep)).toContainText("Paolo Riva");

  // «Sposta in…»: il reparto passa alla seconda divisione.
  await panel(rep).getByRole("button", { name: "Sposta in…" }).click();
  await scegli(panel(rep).getByRole("combobox", { name: `Sposta ${rep} sotto a` }), new RegExp(area2), {
    cerca: area2,
  });
  await panel(rep).getByRole("button", { name: "Sposta", exact: true }).click();
  await expect(panel(rep).getByRole("navigation", { name: "Sotto a" })).toContainText(area2);
  await panel(rep).getByRole("button", { name: "Chiudi" }).click();

  // La ricerca di una persona porta al suo reparto.
  await page.getByRole("searchbox", { name: "Cerca un reparto o una persona" }).fill("Paolo Riva");
  await page.getByRole("list", { name: "Persone" }).getByRole("button", { name: rep }).click();
  await expect(panel(rep)).toBeVisible();
});

test("organigramma: l'import CSV mostra l'anteprima e si conferma", async ({ page }) => {
  await login(page, "admin");
  const a = uniq("Imp");
  const code = `IMP-${Math.floor(Math.random() * 1e7)}`;
  await page.goto("/settings/organization");
  await page.getByRole("button", { name: "Importa", exact: true }).click();
  await page.getByLabel("Contenuto del file CSV").fill(`nome;codice;tipo\n${a};${code};area\n`);
  await page.getByRole("button", { name: "Anteprima" }).click();
  await expect(page.getByText("1 da creare")).toBeVisible();
  await page.getByRole("button", { name: "Conferma l'import" }).click();
  await expect(page.getByText("Import eseguito.")).toBeVisible();
  await expect(page.locator(`[data-unit="${a}"]`)).toBeVisible();
});

test("durante l'anno si cambiano gli importi e si vede che cosa resta da dividere", async ({
  page,
  playwright,
  baseURL,
}) => {
  const s = await setup(await admin(playwright, baseURL!));
  await login(page, "finanza");
  await page.goto(`/budget?period=${s.periodId}`);
  await expect(page.getByTestId("cifre-anno")).toContainText("1.000.000");
  await page.getByRole("button", { name: "Cambia gli importi" }).click();
  const form = page.getByTestId("dividi-anno");
  const amount = (name: string) => form.getByLabel(`Importo di ${name}`, { exact: true });
  await amount(s.area.name).fill("500000");
  // Con tante aree quelle senza importi sotto partono chiuse.
  const below = form.getByRole("button", { name: `Mostra le unità sotto ${s.area.name}` });
  if (await below.isVisible()) await below.click();
  await amount(s.rep.name).fill("600000");
  await expect(form.locator(`[data-area="${s.area.name}"]`)).toContainText("100.000 € di troppo");
  await expect(form.getByRole("button", { name: "Salva gli importi" })).toBeDisabled();
  await amount(s.rep.name).fill("350000");
  await expect(form.locator(`[data-area="${s.area.name}"]`)).toContainText("150.000 €");
  await form.getByRole("button", { name: "Salva gli importi" }).click();
  await expect(page.getByTestId("aree-salvate")).toContainText("Paolo Riva");
  await expect(page.locator(`[data-area="${s.rep.name}"]`)).toContainText("350.000 €");
  await expect(page.locator(`[data-area="${s.area.name}"]`)).toContainText("500.000 €");
});

test("chi riceve il budget di un'area lo trova in «Da fare» e lo divide tra i suoi reparti", async ({
  page,
  playwright,
  baseURL,
}) => {
  const req = await admin(playwright, baseURL!);
  const s = await setup(req);
  const boss = await memberId(req, "Paolo Riva");
  await call(req, "PATCH", `/api/v1/org/units/${s.area.id}`, { manager_id: boss });
  const saved = await call<{ notified: string[] }>(req, "PUT", `/api/v1/budget/periods/${s.periodId}/areas`, {
    areas: [{ allocation_id: s.areaNodeId, amount_cents: 45_000_000 }],
  });
  expect(saved.notified).toEqual(["Paolo Riva"]);

  await login(page, "lead");
  await page.goto("/todo");
  await showAllTodo(page);
  const item = page.locator("li, article").filter({ hasText: s.area.name }).last();
  await expect(item).toContainText("450 k€");
  await item.scrollIntoViewIfNeeded();
  await page.screenshot({ path: test.info().outputPath("da-fare.png") });
  await item.getByRole("link", { name: "Dividi tra i reparti" }).click();
  await expect(page).toHaveURL(new RegExp(`/budget\\?period=${s.periodId}`));
  const form = page.getByTestId("la-mia-area");
  await expect(form).toBeVisible();
  await form.getByLabel(`Importo di ${s.rep.name}`, { exact: true }).fill("120000");
  await form.getByRole("button", { name: "Assegna ai reparti" }).click();
  await expect(page.locator(`[data-area="${s.rep.name}"]`)).toContainText("120.000 €");

  // Diviso il budget, in «Da fare» non c'è più niente.
  await page.goto("/todo");
  await showAllTodo(page);
  await expect(page.getByText(s.area.name)).toHaveCount(0);
});

test("un responsabile di reparto vede solo il suo sottoalbero, anche nel cruscotto", async ({
  page,
  playwright,
  baseURL,
}) => {
  const setupReq = await admin(playwright, baseURL!);
  const s = await setup(setupReq, { repAmount: 10_000_000 });
  // Il tree via API: solo il nodo del reparto.
  await login(page, "lead");
  const tree = await call<{ items: { label: string; kind: string }[] }>(
    page.request,
    "GET",
    `/api/v1/budget/tree?period_id=${s.periodId}`,
  );
  expect(tree.items.map((n) => n.label)).toEqual([s.rep.name]);

  await page.goto(`/budget?period=${s.periodId}`);
  await expect(page.getByRole("heading", { name: `Budget di ${s.rep.name}`, level: 1 })).toBeVisible();
  await expect(page.locator(`[data-area="${s.rep.name}"]`)).toBeVisible();
  await expect(page.locator(`[data-area="${s.area.name}"]`)).toHaveCount(0);
  await expect(page.getByTestId("cifre-anno")).toHaveCount(0);

  // «Il mio budget» nel cruscotto.
  await page.goto("/dashboard");
  const mine = page.getByRole("region", { name: "Il mio budget" }).locator(`[data-mine="${s.rep.name}"]`);
  await expect(mine).toBeVisible();
  await expect(mine).toContainText("100.000");
});

test("chiusura guidata del periodo: anteprima, conferma e annullamento", async ({ page, playwright, baseURL }) => {
  const setupReq = await admin(playwright, baseURL!);
  const s = await setup(setupReq, { repAmount: 30_000_000, late: true });
  await login(page, "finanza");
  await page.goto(`/budget?period=${s.periodId}`);
  await page.getByRole("button", { name: "Chiudi il periodo" }).click();
  const wiz = page.getByRole("region", { name: /^Chiusura del periodo / });
  await expect(wiz.getByText("Tornano all'area sopra").first()).toBeVisible();
  await expect(wiz.getByRole("row", { name: new RegExp(s.rep.name) })).toBeVisible();
  await wiz.getByRole("button", { name: "Avvia la chiusura" }).click();
  await wiz.getByRole("button", { name: "Conferma la chiusura" }).click();
  await expect(wiz.getByText(/Periodo chiuso/)).toBeVisible();
  await wiz.getByRole("button", { name: "Chiudi", exact: true }).click();
  await expect(page.getByRole("button", { name: "Annulla la chiusura" })).toBeVisible();
  await page.getByRole("button", { name: "Annulla la chiusura" }).click();
  await expect(page.getByRole("button", { name: "Annulla la chiusura" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: /Chiusura guidata|Chiudi il periodo/ })).toBeVisible();
});

test("graduatoria per area e periodo: «cosa entra» usa il residuo dello stanziamento dell'area", async ({
  page,
  playwright,
  baseURL,
}) => {
  const setupReq = await admin(playwright, baseURL!);
  const s = await setup(setupReq);
  const { req: dm } = await apiAs(playwright, baseURL!, "dm");
  const inArea = await newRequest(dm, uniq("Richiesta d'area"));
  const outside = await newRequest(dm, uniq("Richiesta altrove"));
  await call(dm, "PATCH", `/api/v1/demand/requests/${inArea.id}`, {
    requesting_unit_id: s.rep.id,
    budget_period_id: s.periodId,
    estimate_low_cents: 50_000_000,
    estimate_high_cents: 60_000_000,
  });
  await call(dm, "PATCH", `/api/v1/demand/requests/${outside.id}`, {
    estimate_low_cents: 10_000_000,
    estimate_high_cents: 10_000_000,
  });

  await login(page, "finanza");
  await page.goto("/control-room");
  await expect(page.locator("[data-cabina-ranking] tbody tr[data-pos]").first()).toBeVisible();
  // Sotto la linea di taglio si vedono le prime cinque richieste: le altre dietro «Mostra tutte».
  const tutte = page.getByTestId("graduatoria-tutte");
  if (await tutte.isVisible()) await tutte.click();
  await expect(
    page.getByRole("link", { name: new RegExp(`^${outside.key}$|Richiesta altrove`) }).first(),
  ).toBeVisible();
  // Con l'area scelta compaiono solo le sue richieste e il budget è il residuo dello stanziamento.
  await scegli(page.getByRole("combobox", { name: "Area", exact: true }), new RegExp(s.area.name), {
    cerca: s.area.name,
  });
  await scegli(page.getByRole("combobox", { name: "Periodo", exact: true }), new RegExp(s.fyName));
  const src = page.locator("#cabina-origine");
  await expect(src).toContainText(s.area.name);
  await expect(src).toContainText("400 k€");
  await expect(page.getByText(inArea.key, { exact: true }).first()).toBeVisible();
  await expect(page.getByText(outside.key, { exact: true })).toHaveCount(0);

  // La scheda della richiesta ha unità e periodo, e propone lo stanziamento.
  await page.goto(`/e/${inArea.key}`);
  page.locator('[data-gruppo="analisi"]').click();
  await expect(page.getByText(new RegExp(`Dal budget di ${s.area.name}`))).toBeVisible();
});

test("chi governa il portafoglio legge il budget delle aree e da lì arriva alle loro richieste", async ({
  page,
  playwright,
  baseURL,
}) => {
  const s = await setup(await admin(playwright, baseURL!), { repAmount: 10_000_000 });
  await login(page, "pmo");
  await page.goto("/control-room");
  const areas = page.getByTestId("budget-aree");
  await scegli(areas.getByRole("combobox", { name: "Periodo" }), new RegExp(s.fyName));
  const area = areas.locator(`[data-area="${s.area.name}"]`);
  await expect(area).toContainText("400.000");
  await expect(areas.locator(`[data-area="${s.rep.name}"]`)).toContainText("100.000");
  await area.getByRole("link", { name: s.area.name }).click();
  await expect(page.locator("#cabina-origine")).toContainText(`Quanto resta a ${s.area.name}`);
  await expect(page.getByTestId("budget-aree")).toHaveCount(0);
  // La scorecard si apre sull'area e sul periodo che si stanno leggendo.
  const more = page.getByTestId("portafoglio-altro");
  await more.locator("summary").click();
  await more.getByRole("link", { name: /^Scorecard/ }).click();
  await expect(page).toHaveURL(/view=scorecard/);
  await expect(page).toHaveURL(/unit=/);
  await expect(page).toHaveURL(/period=/);

  await page.setViewportSize({ width: 375, height: 812 });
  await page.goto("/control-room");
  await expect(page.getByTestId("budget-aree").getByRole("table")).toBeVisible();
  await expectNoHorizontalScroll(page);

  // Chi non governa il portafoglio né segue la finanza non trova il riquadro.
  await login(page, "dm");
  await page.goto("/control-room");
  await expect(page.locator("[data-cabina-ranking]")).toBeVisible();
  await expect(page.getByTestId("budget-aree")).toHaveCount(0);
});

test("a 375 px le aree si leggono e si aprono senza scorrimento orizzontale", async ({ page, playwright, baseURL }) => {
  const s = await setup(await admin(playwright, baseURL!), { repAmount: 10_000_000 });
  await page.setViewportSize({ width: 375, height: 812 });
  await login(page, "finanza");
  await page.goto(`/budget?period=${s.periodId}`);
  await expect(page.locator(`[data-area="${s.area.name}"]`)).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.locator(`[data-area="${s.rep.name}"]`).getByRole("button").click();
  await expect(page.getByTestId("area-aperta")).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.getByRole("button", { name: "Cambia gli importi" }).click();
  await expect(page.getByTestId("dividi-anno")).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.goto("/settings/organization");
  await expect(page.getByRole("heading", { name: "Organigramma", level: 1 })).toBeVisible();
  await expectNoHorizontalScroll(page);
});

test.describe("in inglese", () => {
  test.use({ locale: "en-US" });

  test("aree e organizzazione hanno i testi in inglese", async ({ page, playwright, baseURL }) => {
    const setupReq = await admin(playwright, baseURL!);
    const s = await setup(setupReq, { repAmount: 10_000_000 });
    await login(page, "finanza");
    await page.goto(`/budget?period=${s.periodId}`);
    await expect(page.getByRole("columnheader", { name: "Assigned" })).toBeVisible();
    await page.locator(`[data-area="${s.rep.name}"]`).getByRole("button").click();
    await expect(page.getByRole("heading", { name: "Bring more money here" })).toBeVisible();

    await login(page, "admin");
    await page.goto("/settings/organization");
    await expect(page.getByRole("heading", { name: "Organization chart", level: 1 })).toBeVisible();
    await expect(page.getByRole("button", { name: "Add department" })).toBeVisible();
  });
});
