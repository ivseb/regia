// Il budget scritto dentro la richiesta: chi l'ha aperta dice quanto costa e per che cosa, vede quanto resta all'area che
// paga, chiede ciò che manca e lo manda in approvazione, senza passare dalla Finanza.
import { test, expect, type APIRequestContext } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, newRequest, scegli, uniq } from "../fixtures";

// Esercizi in una fascia di anni tutta loro, per non sovrapporsi agli altri test.
function freshYear() {
  return 6200 + test.info().parallelIndex * 200 + Math.floor(Math.random() * 200);
}

/** Un esercizio aperto, un reparto con 50.000 € e una richiesta che parte da lì, aperta da chi si indica. */
async function setup(fin: APIRequestContext, admin: APIRequestContext, author: APIRequestContext) {
  const fyName = uniq("ES guidato");
  const year = freshYear();
  const fy = await call<{ id: string }>(fin, "POST", "/api/v1/finance/fiscal-years", {
    name: fyName,
    start_date: `${year}-01-01`,
    end_date: `${year}-12-31`,
    envelope_cents: 50_000_000,
  });
  const { items } = await call<{ items: { id: string; root_id: string; status: string }[] }>(
    fin,
    "GET",
    `/api/v1/budget/periods?fiscal_year_id=${fy.id}`,
  );
  const period = items[0];
  if (period.status === "planning") await call(fin, "POST", `/api/v1/budget/periods/${period.id}/open`);
  const unitName = uniq("Reparto");
  const unit = await call<{ id: string }>(admin, "POST", "/api/v1/org/units", { name: unitName, kind: "department" });
  const area = await call<{ id: string }>(fin, "POST", "/api/v1/budget/allocations", {
    period_id: period.id,
    parent_id: period.root_id,
    org_unit_id: unit.id,
    amount_cents: 5_000_000,
  });
  const r = await newRequest(author, uniq("Richiesta da finanziare"));
  await call(admin, "PATCH", `/api/v1/demand/requests/${r.id}`, {
    requesting_unit_id: unit.id,
    budget_period_id: period.id,
  });
  return { fyName, fyId: fy.id, unitName, areaId: area.id, ...r };
}

type Sheet = { budget: { status: string; total_cents: number } | null; areas: { asked_cents: number }[] };

test("chi ha aperto la richiesta ne scrive il budget, chiede ciò che manca e lo manda in approvazione", async ({
  page,
  playwright,
  baseURL,
}) => {
  const fin = (await apiAs(playwright, baseURL!, "finanza")).req;
  const admin = (await apiAs(playwright, baseURL!, "admin")).req;
  const author = (await apiAs(playwright, baseURL!, "lead")).req;
  const s = await setup(fin, admin, author);
  const read = () => call<Sheet>(author, "GET", `/api/v1/demand/requests/${s.key}/budget`);
  await page.setViewportSize({ width: 375, height: 812 });
  await login(page, "lead");
  await page.goto(`/e/${s.key}?tab=details`);
  const box = page.getByRole("region", { name: "Budget e costi" });
  const form = box.getByRole("form", { name: `Budget ${s.fyName}` });
  await expect(form).toContainText(`Dal budget di ${s.unitName}, perché la richiesta parte da lì.`);
  await expect(form.getByTestId("resta-area")).toHaveText(/50\.000/);
  const send = form.getByRole("button", { name: "Manda in approvazione" });
  await expect(send).toBeDisabled();

  // Un importo che non si legge si ferma qui, e senza categoria non si va avanti.
  const amount = form.getByLabel("Quanto costa", { exact: true });
  await amount.fill("sessanta");
  await expect(form.getByText("Non leggo questo importo. Scrivilo così: 60.000")).toBeVisible();
  await amount.fill("60000");
  await expect(send).toBeDisabled();
  await scegli(form.getByRole("combobox", { name: "Per che cosa" }), /Consulenz/);
  await expect(form).toContainText(/All'area mancano 10\.000\s€/);
  await expectNoHorizontalScroll(page);
  await form.getByRole("button", { name: /^Chiedi 10\.000\s€ / }).click();
  await expect(form).toContainText(/10\.000\s€ già chiesti/);
  await expect(form.getByRole("button", { name: /^Chiedi/ })).toHaveCount(0);
  expect((await read()).areas.some((a) => a.asked_cents === 1_000_000)).toBe(true);

  // Con un costo che ci sta il budget va in approvazione, e qui si legge chi decide.
  await amount.fill("40.000");
  await expect(form.getByTestId("resta-area")).toHaveText(/10\.000/);
  await send.click();
  await expect(form).toHaveCount(0);
  await expect(box).toContainText(/40\.000/);
  const { budget } = await read();
  expect(["submitted", "approved"]).toContain(budget?.status);
  expect(budget?.total_cents).toBe(4_000_000);
});

test("una bozza lasciata a metà si riapre dov'era, si completa e si elimina", async ({ page, playwright, baseURL }) => {
  const fin = (await apiAs(playwright, baseURL!, "finanza")).req;
  const admin = (await apiAs(playwright, baseURL!, "admin")).req;
  const s = await setup(fin, admin, admin);
  const { categories } = await call<{ categories: { id: string; code: string }[] }>(
    fin,
    "GET",
    "/api/v1/finance/overview",
  );
  await call(fin, "PUT", `/api/v1/demand/requests/${s.key}/budget`, {
    fiscal_year_id: s.fyId,
    action: "save",
    lines: [
      { cost_category_id: (categories.find((c) => c.code === "CONS") ?? categories[0]).id, amount_cents: 200_000 },
    ],
  });
  await login(page, "finanza");
  await page.goto(`/e/${s.key}?tab=details`);
  const box = page.getByRole("region", { name: "Budget e costi" });
  const form = box.getByRole("form", { name: `Budget ${s.fyName}` });
  await expect(form.getByLabel("Quanto costa", { exact: true })).toHaveValue("2.000");
  await form.getByRole("button", { name: "Aggiungi una voce" }).click();
  await form.getByLabel("Quanto costa la voce 2").fill("500");
  await scegli(form.getByRole("combobox", { name: "Per che cosa è la voce 2" }), /Licenz/);
  await expect(form).toContainText(/Totale\s2\.500\s€/);
  await form.getByRole("button", { name: "Salva la bozza" }).click();
  await expect(form.getByText("Bozza salvata.")).toBeVisible();

  // Le voci salvate restano dopo aver ricaricato, e la bozza si elimina.
  await page.reload();
  await expect(form.getByLabel("Quanto costa la voce 2")).toHaveValue("500");
  await form.getByRole("button", { name: "Elimina la bozza" }).click();
  await form.getByRole("button", { name: "Elimino la bozza del budget?" }).click();
  await expect(form.getByLabel("Quanto costa", { exact: true })).toHaveValue("");
});
