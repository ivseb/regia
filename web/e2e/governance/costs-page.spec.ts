// La pagina Costi: una fattura scala il suo ordine e lo si legge prima di registrarla; una spesa registrata senza ordine
// si collega dopo; un file si importa senza preparare niente, con le righe da correggere dette prima.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, newRequest, scegli, uniq } from "../fixtures";
import { budgetApprovato } from "../budget";

test("la fattura scala il suo ordine, si corregge sul posto e le altre entrano da un file", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const r = await newRequest(req, uniq("App sportelli"));
  await budgetApprovato(playwright, baseURL!, r.key); // 10.000 €
  const order = uniq("ORD");
  const ov = await call<{ fiscal_years: { start_date: string; status: string }[] }>(
    req,
    "GET",
    "/api/v1/finance/overview",
  );
  const day = ov.fiscal_years.find((y) => y.status === "open")!.start_date;

  await login(page, "admin");
  await page.goto(`/finance?tab=costs&request=${r.key}`);
  await page.getByRole("button", { name: "Ordine o contratto" }).click();
  let form = page.getByRole("form", { name: "Ordine o contratto" });
  await form.getByLabel("Fornitore").fill("Officina srl");
  await form.getByLabel("Importo").fill("8000");
  await form.getByLabel("Data").fill(day);
  await form.getByLabel("Numero dell'ordine").fill(order);
  await expect(page.getByTestId("costi-effetto")).toContainText(/Ci sta: dopo restano 2\.000/);
  await form.getByRole("button", { name: "Registra", exact: true }).click();
  const orders = page.getByTestId("ordini-aperti");
  await expect(orders.getByRole("row", { name: new RegExp(`${order} Officina`) })).toContainText(/8\.000/);

  // L'unico ordine aperto della richiesta è già scelto.
  await page.getByRole("button", { name: "Fattura o spesa" }).click();
  form = page.getByRole("form", { name: "Fattura o spesa" });
  await form.getByLabel("Importo").fill("3000");
  await form.getByLabel("Data").fill(day);
  await expect(page.getByTestId("costi-effetto")).toContainText(/scende da 8\.000.* a 5\.000/);
  await form.getByRole("button", { name: "Registra", exact: true }).click();
  await expect(orders.getByRole("row", { name: new RegExp(`${order} Officina`) })).toContainText(/3\.000.*5\.000/);

  // Una spesa senza ordine si collega dopo, correggendola.
  await scegli(form.getByRole("combobox", { name: "Per quale ordine" }), "Nessun ordine");
  await form.getByLabel("Importo").fill("1000");
  await form.getByLabel("Data").fill(day);
  await form.getByLabel("Numero della fattura").fill(`${order}-F2`);
  await form.getByRole("button", { name: "Registra", exact: true }).click();
  const loose = page.getByRole("region", { name: "Spese senza ordine" });
  await loose.getByRole("button", { name: "Correggi" }).click();
  const fix = page.getByRole("form", { name: "Correggi la voce" });
  await scegli(fix.getByRole("combobox", { name: "Per quale ordine" }), new RegExp(order));
  await fix.getByRole("button", { name: "Salva la correzione" }).click();
  await expect(loose).toHaveCount(0);
  await expect(orders.getByRole("row", { name: new RegExp(`${order} Officina`) })).toContainText(/4\.000.*4\.000/);
  await page.setViewportSize({ width: 375, height: 800 });
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("costi-375.png"), fullPage: true });
  await page.setViewportSize({ width: 1400, height: 900 });

  await page.getByRole("button", { name: "Importa da Excel" }).click();
  const [y, m, d] = day.split("-");
  const csv = `Data fattura;Imponibile;N. fattura;N. ordine\n${d}/${m}/${y};500,00;${order}-F3;${order}\n${d}/${m}/${y};10,00;${order}-F4;MANCA\n`;
  await page
    .getByLabel("File Excel o CSV")
    .setInputFiles({ name: "fatture.csv", mimeType: "text/csv", buffer: Buffer.from(csv) });
  const outcome = page.getByTestId("importa-esito");
  await expect(outcome).toContainText("Riga 3");
  await expect(outcome).toContainText(/ordine "MANCA" non trovato/);
  await outcome.getByRole("button", { name: "Importa una riga" }).click();
  await expect(page.getByText("Importata una riga.")).toBeVisible();
  await expect(orders.getByRole("row", { name: new RegExp(`${order} Officina`) })).toContainText(/4\.500.*3\.500/);
  await req.dispose();
});
