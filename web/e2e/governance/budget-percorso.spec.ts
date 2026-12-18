// Percorso guidato del budget dalla richiesta (verifica di usabilità, G18): «Prepara il budget» nella
// scheda della richiesta apre la Finanza con la richiesta già scelta, l'esercizio del suo periodo di
// competenza e il modulo aperto; «Crea e invia in approvazione» fa bozza e invio in un passo. Una bozza
// lasciata a metà si riapre da lì («Completa il budget»).
import { test, expect, type APIRequestContext } from "@playwright/test";
import { apiAs, call, login, newRequest, uniq, valoreScelto } from "../fixtures";

// Esercizi in una fascia di anni tutta loro, per non sovrapporsi agli altri test.
function freshYear() {
  return 6200 + test.info().parallelIndex * 200 + Math.floor(Math.random() * 200);
}

/** Esercizio aperto con il suo periodo, e una richiesta di competenza di quel periodo. */
async function setup(req: APIRequestContext, admin: APIRequestContext) {
  const fyName = uniq("ES guidato");
  const year = freshYear();
  const fy = await call<{ id: string }>(req, "POST", "/api/v1/finance/fiscal-years", {
    name: fyName,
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
  const title = uniq("Richiesta da finanziare");
  const r = await newRequest(admin, title);
  await call(admin, "PATCH", `/api/v1/demand/requests/${r.id}`, { budget_period_id: items[0].id });
  return { fyName, fyId: fy.id, title, ...r };
}

test("dalla richiesta al budget in approvazione: richiesta ed esercizio già scelti, un solo invio", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "finanza");
  const s = await setup(req, (await apiAs(playwright, baseURL!, "admin")).req);
  await login(page, "finanza");
  await page.goto(`/e/${s.key}?scheda=dettagli`);
  const go = page.getByTestId("prepara-budget");
  await expect(go).toHaveText("Prepara il budget");
  await go.click();

  // In Finanza: l'esercizio del periodo della richiesta, il modulo aperto con la richiesta scelta.
  await expect(page).toHaveURL(new RegExp(`/finanza\\?richiesta=${s.key}`));
  await expect(page.getByRole("combobox", { name: "Esercizio", exact: true })).toContainText(s.fyName);
  const form = page.getByTestId("nuovo-budget");
  await expect(form).toBeVisible();
  await expect(form.getByTestId("budget-elemento")).toContainText(s.title);
  expect(await valoreScelto(form.getByTestId("budget-elemento"))).toBe(s.key);
  await form.getByLabel(/^Importo/).fill("1500");
  await form.getByRole("button", { name: "Crea e invia in approvazione" }).click();
  await expect(form).toHaveCount(0);

  const { items } = await call<{ items: { fiscal_year_id: string; status: string; total_cents: number }[] }>(
    req,
    "GET",
    `/api/v1/finance/budgets?element=${s.key}&all=true`,
  );
  expect(items).toHaveLength(1);
  expect(items[0].fiscal_year_id).toBe(s.fyId);
  expect(["submitted", "approved"]).toContain(items[0].status);
  expect(items[0].total_cents).toBe(150_000);

  // Con il budget in approvazione il pulsante non c'è più.
  await page.goto(`/e/${s.key}?scheda=dettagli`);
  await expect(page.getByRole("region", { name: "Budget e costi" })).toBeVisible();
  await expect(page.getByTestId("prepara-budget")).toHaveCount(0);
});

test("una bozza lasciata a metà si riapre dalla richiesta, pronta da inviare", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "finanza");
  const s = await setup(req, (await apiAs(playwright, baseURL!, "admin")).req);
  const ov = await call<{ categories: { id: string; code: string }[] }>(req, "GET", "/api/v1/finance/overview");
  const cat = (ov.categories.find((c) => c.code === "CONS") ?? ov.categories[0]).id;
  await call(req, "POST", "/api/v1/finance/budgets", {
    element: s.key,
    fiscal_year_id: s.fyId,
    kind: "requested",
    lines: [{ cost_category_id: cat, amount_cents: 200_000 }],
  });

  await login(page, "finanza");
  await page.goto(`/e/${s.key}?scheda=dettagli`);
  const go = page.getByTestId("prepara-budget");
  await expect(go).toHaveText("Completa il budget");
  await go.click();
  // La bozza si apre da sola, con «Invia in approvazione» a portata.
  const detail = page.getByRole("region", { name: new RegExp(`Budget ${s.key}`) });
  await expect(detail).toBeVisible();
  await expect(page.getByTestId("nuovo-budget")).toHaveCount(0);
  await detail.getByRole("button", { name: "Invia in approvazione" }).click();
  await expect
    .poll(
      async () =>
        (await call<{ items: { status: string }[] }>(req, "GET", `/api/v1/finance/budgets?element=${s.key}&all=true`))
          .items[0]?.status,
    )
    .not.toBe("draft");
});
