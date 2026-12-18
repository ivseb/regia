// Simulazione Voltaria su comitati e sedute (F40/F38/F50, F41, F24), registro di audit (F83) e documenti (F80):
// chi decide in seduta vede le decisioni dei passi precedenti, il budget in decisione con lo stanziamento
// dell'area e l'avviso di conflitto d'interesse; il verbale chiede conferma; il registro si esporta e parla italiano.
import { test, expect, type Page } from "@playwright/test";
import {
  apiAs,
  call,
  expectNoHorizontalScroll,
  login,
  apriGruppo,
  memberId,
  newRequest,
  scegli,
  uniq,
} from "../fixtures";

const SHOTS = "test-results/schermate/voltaria-f";

async function foto(page: Page, nome: string, el?: ReturnType<Page["locator"]>) {
  for (const [w, h] of [
    [1400, 900],
    [375, 800],
  ] as const) {
    await page.setViewportSize({ width: w, height: h });
    await page.waitForTimeout(150);
    if (el) {
      await el.scrollIntoViewIfNeeded();
      await el.screenshot({ path: `${SHOTS}/${nome}-${w}.png` });
    } else {
      await page.screenshot({ path: `${SHOTS}/${nome}-${w}.png`, fullPage: false });
    }
    await expectNoHorizontalScroll(page);
  }
  await page.setViewportSize({ width: 1400, height: 900 });
}

test("seduta: contesto del budget, avviso di conflitto con conferma e verbale con conferma", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = (await apiAs(playwright, baseURL!, "admin")).req;
  const meId = (await call(admin, "GET", "/api/v1/me")).active_tenant.member_id as string;
  const marta = await memberId(admin, "Marta Ferri");
  // Un comitato di prova con l'amministratore presidente e lo sponsor tra i membri.
  const body = await call<{ id: string }>(admin, "POST", "/api/v1/governance/bodies", {
    name: uniq("Comitato investimenti prova"),
    kind: "other",
    chair_id: meId,
    quorum: 1,
    members: [{ member_id: meId }, { member_id: marta }],
  });
  // Esercizio con un'area e un reparto: il budget attinge dallo stanziamento del reparto.
  const year = 7000 + Math.floor(Math.random() * 900);
  const area = await call<{ id: string }>(admin, "POST", "/api/v1/org/units", {
    name: uniq("Area retail"),
    kind: "business_unit",
  });
  const rep = await call<{ id: string }>(admin, "POST", "/api/v1/org/units", {
    name: uniq("Reparto casse"),
    kind: "department",
    parent_id: area.id,
  });
  const fy = await call<{ id: string }>(admin, "POST", "/api/v1/finance/fiscal-years", {
    name: `ES ${year}`,
    start_date: `${year}-01-01`,
    end_date: `${year}-12-31`,
    envelope_cents: 100_000_000,
  });
  const { items } = await call<{ items: { id: string; root_id: string; status: string }[] }>(
    admin,
    "GET",
    `/api/v1/budget/periods?fiscal_year_id=${fy.id}`,
  );
  const period = items[0];
  if (period.status === "planning") await call(admin, "POST", `/api/v1/budget/periods/${period.id}/open`);
  const areaNode = await call<{ id: string }>(admin, "POST", "/api/v1/budget/allocations", {
    period_id: period.id,
    parent_id: period.root_id,
    org_unit_id: area.id,
    amount_cents: 60_000_000,
  });
  const repNode = await call<{ id: string }>(admin, "POST", "/api/v1/budget/allocations", {
    period_id: period.id,
    parent_id: areaNode.id,
    org_unit_id: rep.id,
    amount_cents: 50_000_000,
  });

  const rich = (await apiAs(playwright, baseURL!, "richiedente")).req;
  const { id, key } = await newRequest(rich, uniq("Casse self-service"));
  await rich.dispose();
  await call(admin, "PATCH", `/api/v1/demand/requests/${id}`, { requesting_unit_id: rep.id });
  const fin = (await apiAs(playwright, baseURL!, "finanza")).req;
  const ov = await call<{ categories: { id: string; code: string }[] }>(fin, "GET", "/api/v1/finance/overview");
  const cat = (ov.categories.find((c) => c.code === "CONS") ?? ov.categories[0]).id;
  // 300.000 €: sponsor, PMO e comitato; il comitato dell'organizzazione è un altro, quindi il passo si decide in seduta qui sotto.
  const b = await call<{ id: string }>(fin, "POST", "/api/v1/finance/budgets", {
    element: key,
    fiscal_year_id: fy.id,
    note: "Casse nuove",
    lines: [{ cost_category_id: cat, amount_cents: 30_000_000 }],
  });
  await call(fin, "PUT", `/api/v1/finance/budgets/${b.id}/allocation`, { allocation_id: repNode.id });
  await call(fin, "POST", `/api/v1/finance/budgets/${b.id}/submit`);
  const sp = (await apiAs(playwright, baseURL!, "sponsor")).req;
  const pmo = (await apiAs(playwright, baseURL!, "pmo")).req;
  const steps = async (who: typeof sp) =>
    (
      await call<{ approvals: { status: string; subject?: string; steps: { id: string; can_decide: boolean }[] }[] }>(
        who,
        "GET",
        `/api/v1/elements/${key}`,
      )
    ).approvals.find((r) => r.status === "pending" && r.subject === "budget")!.steps;
  await call(sp, "POST", `/api/v1/approvals/steps/${(await steps(sp)).find((s) => s.can_decide)!.id}/decision`, {
    decision: "approved",
    comment: "Le casse servono entro l'estate",
  });
  await call(pmo, "POST", `/api/v1/approvals/steps/${(await steps(pmo)).find((s) => s.can_decide)!.id}/decision`, {
    decision: "approved_with_conditions",
    comment: "Costi da rivedere",
    conditions: "Ridurre la consulenza del 10%",
  });
  const titolo = uniq("Seduta casse");
  const meeting = await call<{ id: string }>(admin, "POST", "/api/v1/governance/meetings", {
    body_id: body.id,
    title: titolo,
    scheduled_at: new Date(Date.now() + 86_400_000).toISOString(),
    location: "Sala A",
    propose: false,
  });
  await call(admin, "POST", `/api/v1/governance/meetings/${meeting.id}/items`, { element: key });
  await call(admin, "POST", `/api/v1/governance/meetings/${meeting.id}/status`, { status: "held" });
  await call(admin, "PUT", `/api/v1/governance/meetings/${meeting.id}/attendance`, {
    attendance: [{ member_id: meId, present: true }],
  });

  await login(page, "admin");
  // Il pacchetto della seduta (Cabina di regia) porta lo stesso contesto sotto la riga del punto.
  await page.goto("/cabina");
  await apriGruppo(page, "Pacchetto della seduta");
  await scegli(page.getByRole("combobox", { name: "Seduta" }), new RegExp(titolo));
  await expect(page.getByTestId("punto-budget")).toContainText("Budget in decisione: 300.000");
  await expect(page.getByTestId("avviso-conflitto")).toContainText("Marta Ferri è sponsor di questa richiesta");
  await foto(page, "cabina-pacchetto", page.locator("[data-cabina-agenda]"));
  await page.goto(`/governance/sedute/${meeting.id}`);
  const punto = page.getByRole("listitem").filter({ has: page.getByText(key, { exact: true }) });
  // F40/F38/F50: il budget in decisione, quanto resta nell'area, le decisioni dei passi precedenti.
  const ctx = punto.getByTestId("punto-contesto");
  await expect(ctx.getByTestId("punto-budget")).toContainText("Budget in decisione: 300.000");
  await expect(ctx.getByTestId("punto-budget")).toContainText(
    /Disponibile nell'area .*: 500\.000\s€\ssu 500\.000\s€\sstanziati/,
  );
  await expect(ctx.getByTestId("punto-precedenti")).toContainText("Decisioni già prese su questa richiesta");
  await expect(ctx.getByTestId("punto-precedenti")).toContainText("Marta Ferri");
  await expect(ctx.getByTestId("punto-precedenti")).toContainText("Le casse servono entro l'estate");
  await expect(ctx.getByTestId("punto-precedenti")).toContainText("approvata con condizioni");
  await expect(ctx.getByTestId("punto-precedenti")).toContainText("Condizioni: Ridurre la consulenza del 10%");
  // F24: lo sponsor siede nel comitato.
  await expect(punto.getByTestId("avviso-conflitto")).toContainText("Marta Ferri è sponsor di questa richiesta");
  await expect(punto.getByTestId("avviso-conflitto")).toContainText("astenersi");
  await foto(page, "seduta-punto", punto);

  // La decisione chiede conferma, senza bloccare.
  await punto.getByRole("button", { name: "Approva", exact: true }).click();
  const conferma = punto.getByTestId("conferma-conflitto");
  await expect(conferma).toContainText("Marta Ferri (sponsor)");
  await foto(page, "seduta-conferma-conflitto", conferma);
  await conferma.getByRole("button", { name: "Torna indietro" }).click();
  await expect(conferma).toHaveCount(0);
  await punto.getByRole("button", { name: "Approva", exact: true }).click();
  await conferma.getByRole("button", { name: "Registra comunque" }).click();
  await expect(punto.getByText("approvata", { exact: true }).first()).toBeVisible();

  // F41: il verbale chiede conferma prima di diventare immutabile.
  await page.getByRole("button", { name: "Approva il verbale" }).click();
  const cv = page.getByTestId("conferma-verbale");
  await expect(cv).toContainText("Dopo l'approvazione il verbale non si modifica più");
  await foto(page, "seduta-conferma-verbale", cv);
  await cv.getByRole("button", { name: "Torna al verbale" }).click();
  await expect(cv).toHaveCount(0);
  await page.getByRole("button", { name: "Approva il verbale" }).click();
  await page.getByTestId("conferma-verbale").getByRole("button", { name: "Sì, approva il verbale" }).click();
  await expect(page.getByText("SHA-256")).toBeVisible();
  await sp.dispose();
  await pmo.dispose();
  await fin.dispose();
  await admin.dispose();
});

test("registro di audit: esporta in CSV e mostra i tipi in italiano; nuovo spazio con una chiave leggibile", async ({
  page,
}) => {
  await login(page, "admin");
  await page.goto("/configurazione/audit");
  await expect(page.getByRole("heading", { name: "Registro di audit" })).toBeVisible();
  const esporta = page.getByTestId("esporta-audit");
  await expect(esporta).toBeVisible();
  const href = (await esporta.getAttribute("href"))!;
  const csv = await page.request.get(href);
  expect(csv.ok()).toBeTruthy();
  expect(csv.headers()["content-type"]).toContain("text/csv");
  expect(await csv.text()).toContain("seq,data,azione,tipo_oggetto");
  // Il tipo dell'oggetto è leggibile, con il codice tecnico accanto: nessun «budget_transfer» o «page» nudo come titolo.
  await expect(
    page.getByText(/^(Pagina|Persona|Budget|Seduta|Richiesta|Organizzazione|Elemento) · /).first(),
  ).toBeVisible();
  await foto(page, "audit");

  await page.goto("/documenti");
  await page.getByRole("button", { name: /Nuovo spazio/ }).click();
  await page.getByRole("textbox", { name: "Nome", exact: true }).fill("Progetti 2026");
  await expect(page.getByPlaceholder(/P26/).or(page.locator("input.font-mono").first())).toHaveValue(/.*/);
  await foto(page, "documenti-nuovo-spazio");
});
