// Importo approvato diverso dal presentato (G9), «in approvazione» nell'albero «Budget per area» e avviso «In
// approvazione da altri» alla creazione di un budget: i dati si preparano via API, le schermate si guardano a 1400 e
// a 375 px (gli screenshot vanno in test-results/schermate/voltaria-g/).
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, newRequest, scegli, uniq } from "../fixtures";

const SHOTS = "test-results/schermate/voltaria-g";

const usedYears = new Set<number>();
function freshYear() {
  const base = 6000 + test.info().parallelIndex * 300;
  let y: number;
  do y = base + Math.floor(Math.random() * 300);
  while (usedYears.has(y));
  usedYears.add(y);
  return y;
}

async function foto(page: Page, nome: string, el?: ReturnType<Page["locator"]>) {
  for (const [w, h] of [
    [1400, 900],
    [375, 800],
  ] as const) {
    await page.setViewportSize({ width: w, height: h });
    await page.waitForTimeout(200);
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

test("chi chiude la catena approva un importo più basso: albero, avviso degli altri e scheda della finanza", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = (await apiAs(playwright, baseURL!, "admin")).req;
  const fin = (await apiAs(playwright, baseURL!, "finanza")).req;
  // Un reparto con un nodo da 100.000 €.
  const area = await call<{ id: string }>(admin, "POST", "/api/v1/org/units", {
    name: uniq("Area imp"),
    kind: "business_unit",
  });
  const repName = uniq("Reparto imp");
  const rep = await call<{ id: string }>(admin, "POST", "/api/v1/org/units", {
    name: repName,
    kind: "department",
    parent_id: area.id,
  });
  const year = freshYear();
  const fyName = uniq("ES");
  const fy = await call<{ id: string }>(admin, "POST", "/api/v1/finance/fiscal-years", {
    name: fyName,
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
    amount_cents: 10_000_000,
  });

  // Due richieste del reparto: la prima ha un budget da 40.000 € in approvazione (un solo passo: lo sponsor).
  const a = await newRequest(admin, uniq("Casse nuove"));
  const b = await newRequest(admin, uniq("Totem"));
  for (const r of [a, b]) await call(admin, "PATCH", `/api/v1/demand/requests/${r.id}`, { requesting_unit_id: rep.id });
  const ov = await call<{ categories: { id: string; code: string }[] }>(fin, "GET", "/api/v1/finance/overview");
  const cat = (ov.categories.find((c) => c.code === "CONS") ?? ov.categories[0]).id;
  const budgetA = await call<{ id: string }>(fin, "POST", "/api/v1/finance/budgets", {
    element: a.key,
    fiscal_year_id: fy.id,
    note: "Casse nuove",
    lines: [{ cost_category_id: cat, amount_cents: 4_000_000 }],
  });
  await call(fin, "PUT", `/api/v1/finance/budgets/${budgetA.id}/allocation`, { allocation_id: repNode.id });
  await call(fin, "POST", `/api/v1/finance/budgets/${budgetA.id}/submit`);

  // L'avviso «In approvazione da altri»: 70.000 € più i 40.000 € in attesa superano i 100.000 € del nodo.
  await login(page, "admin");
  await page.goto("/finanza");
  await scegli(page.getByRole("combobox", { name: "Esercizio", exact: true }), new RegExp(fyName));
  await page.getByRole("button", { name: "Nuovo budget" }).click();
  await scegli(page.getByTestId("budget-elemento"), new RegExp(b.key), { cerca: b.key });
  const src = page.getByRole("region", { name: "Attinge da" });
  await page.getByLabel(/^Importo/).fill("70000");
  await expect(src.getByTestId("link-numbers").locator('[data-k="pending"]')).toContainText(/40\.?000/);
  const avviso = src.getByTestId("link-pending-exceeds");
  await expect(avviso).toContainText("oltre lo stanziamento");
  await expect(avviso).toContainText(/10\.?000/);
  await foto(page, "avviso-in-approvazione", src);
  await page.getByLabel(/^Importo/).fill("30000");
  await expect(src.getByTestId("link-pending-exceeds")).toHaveCount(0);

  // L'albero mostra «in approvazione» sotto l'impegnato del reparto.
  await page.goto(`/budget?periodo=${period.id}`);
  const riga = page.locator("tr[data-node]").filter({ hasText: repName });
  await expect(riga.getByTestId("node-pending")).toContainText(/in approvazione: .*40\.?000/);
  const rigaArea = page.locator("tr[data-node]").filter({ hasText: "Area imp" }).first();
  await expect(rigaArea.getByTestId("node-pending")).toContainText(/40\.?000/); // sale fino all'area
  await foto(page, "albero-in-approvazione");

  // Lo sponsor vede il riquadro «Importo approvato» nella scheda, sceglie 25.000 € e non può superare il presentato.
  await page.context().clearCookies();
  await login(page, "sponsor");
  await page.goto(`/e/${a.key}?scheda=approvazioni`);
  const panel = page.getByTestId("budget-in-decisione").first();
  await panel.getByRole("button", { name: "Vedi le righe del budget" }).click();
  const box = panel.getByTestId("importo-approvato");
  await expect(box).toContainText("Importo approvato (facoltativo)");
  await expect(box.getByTestId("importo-esito")).toContainText("Si approverà l'importo presentato");
  await box.getByLabel("Importo approvato (facoltativo)").fill("50000");
  await box.getByRole("button", { name: "Imposta l'importo" }).click();
  await expect(box.getByRole("alert")).toContainText("non può superare");
  await box.getByLabel("Importo approvato (facoltativo)").fill("25000");
  await box.getByRole("button", { name: "Imposta l'importo" }).click();
  await expect(box.getByTestId("importo-esito")).toContainText(/Si approverà .*25\.?000.* invece di .*40\.?000/);
  await foto(page, "importo-approvato", box);

  // Decide (via API, con l'importo già indicato): il budget si riduce e la finanza lo legge.
  const sp = (await apiAs(playwright, baseURL!, "sponsor")).req;
  const d = await call<{
    approvals: { status: string; subject?: string; steps: { id: string; can_decide: boolean }[] }[];
  }>(sp, "GET", `/api/v1/elements/${a.key}`);
  const step = d.approvals
    .find((r) => r.status === "pending" && r.subject === "budget")!
    .steps.find((s) => s.can_decide)!;
  await call(sp, "POST", `/api/v1/approvals/steps/${step.id}/decision`, {
    decision: "approved",
    comment: "Va bene, ma a 25 mila",
  });
  const ap = await call<{ total_cents: number; presented_cents: number; status: string }>(
    fin,
    "GET",
    `/api/v1/finance/budgets/${budgetA.id}`,
  );
  expect([ap.status, ap.total_cents, ap.presented_cents]).toEqual(["approved", 2_500_000, 4_000_000]);

  await page.context().clearCookies();
  await login(page, "finanza");
  await page.goto(`/finanza?tab=budget&richiesta=${a.key}`);
  await page.getByRole("button", { name: a.key, exact: true }).click();
  await expect(page.getByTestId("budget-ridotto").first()).toContainText(/Presentato .*40\.?000.*approvato .*25\.?000/);
  await foto(page, "budget-ridotto", page.getByTestId("budget-ridotto").first());

  // Nell'albero l'impegnato è 25.000 € e la nota «in approvazione» è sparita.
  await page.goto(`/budget?periodo=${period.id}`);
  const dopo = page.locator("tr[data-node]").filter({ hasText: repName });
  await expect(dopo).toContainText(/25\.?000/);
  await expect(dopo.getByTestId("node-pending")).toHaveCount(0);
  await foto(page, "albero-dopo");
  for (const r of [admin, fin, sp]) await r.dispose();
});
