// Prima ondata di correzioni di usabilità, sessione 1B: approvazioni e soldi.
//   - G4: un controllo bloccante porta dove si rimedia («Aggiorna la stima» apre il modulo dei dati);
//   - G7: i dati della domanda si cambiano dopo la creazione;
//   - B1: un'approvazione chiesta per errore si ritira, con la motivazione, e la richiesta torna indietro;
//   - N2: la Sintesi avvisa «budget non approvato» e, a chi amministra il processo, mostra il controllo;
//   - G6: lo sponsor vede le righe del budget che deve decidere.
import { test, expect } from "@playwright/test";
import { advance, apiAs, call, expectNoHorizontalScroll, login, newRequest, uniq } from "../fixtures";
import { budgetApprovato } from "../budget";

// Esercizi in una fascia di anni tutta loro (non si sovrappongono a quelli degli altri test).
function freshYear() {
  return 7000 + test.info().parallelIndex * 300 + Math.floor(Math.random() * 300);
}

test("rimedio della stima, dati della domanda e ritiro dell'approvazione", async ({ page, playwright, baseURL }) => {
  const dm = await apiAs(playwright, baseURL!, "dm");
  const { id, key } = await newRequest(dm.req, uniq("Archivio fatture"));
  await advance(dm.req, id, "Triage", "Valutazione");

  await login(page, "dm");
  await page.goto(`/e/${key}`);
  // G4: senza stima il passaggio è bloccato e il pulsante porta al rimedio.
  const next = page.getByRole("button", { name: "Passa alla prioritizzazione" });
  await expect(next).toBeDisabled();
  await page.getByRole("button", { name: "Aggiorna la stima" }).first().click();
  const form = page.getByRole("form", { name: "Modifica i dati" });
  await expect(form).toBeVisible();
  // G7: stima e data desiderata dallo stesso modulo.
  await form.getByLabel("Minimo k€").fill("20");
  await form.getByLabel("Massimo k€").fill("30");
  await form.getByLabel("Data desiderata").fill("2027-04-30");
  await form.getByRole("button", { name: "Salva" }).click();
  await expect(form).toBeHidden();
  await expect(page.getByText("30.000 €").or(page.getByText("30 k€")).first()).toBeVisible();

  await next.click();
  await expect(page.getByText("Fase attuale: Prioritizzazione")).toBeVisible();
  // Il piano di rilascio serve dopo l'approvazione (campo obbligatorio di Pianificazione).
  const el = await call(dm.req, "GET", `/api/v1/elements/${id}`);
  await call(dm.req, "PATCH", `/api/v1/elements/${id}`, {
    version: el.element.version,
    fields: { piano_rilascio: "https://intranet.example.com/rilasci/piano" },
  });
  await budgetApprovato(playwright, baseURL!, key); // la richiesta si approva dopo il budget (N2)
  await page.reload();
  await page.getByRole("button", { name: "Chiedi l'approvazione" }).click();
  await expect(page.getByText("Fase attuale: Approvazione")).toBeVisible();

  // B1: ritiro con motivazione; la richiesta torna in Prioritizzazione.
  await page.goto(`/e/${key}?scheda=approvazioni`);
  await page.getByRole("button", { name: "Ritira la richiesta di approvazione" }).click();
  const ritira = page.getByRole("button", { name: "Ritira", exact: true });
  await expect(ritira).toBeDisabled();
  await page
    .getByLabel("Perché la ritiri (resta nella storia)")
    .fill("Chiesta per errore: manca il parere della sicurezza");
  await ritira.click();
  await expect(page.getByText("Fase attuale: Prioritizzazione")).toBeVisible();
  await expect(page.getByText("ritirata").filter({ visible: true }).first()).toBeVisible();
  const d = await call<{ element: { state: string }; approvals: { status: string }[] }>(
    dm.req,
    "GET",
    `/api/v1/elements/${key}`,
  );
  expect(d.element.state).toBe("Prioritizzazione");
  expect(d.approvals[0].status).toBe("cancelled");
  await dm.req.dispose();
});

test("Sintesi: budget non approvato, controllo del processo per l'amministratore, righe per lo sponsor", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const { id, key } = await newRequest(admin.req, uniq("Rinnovo postazioni"));
  await advance(admin.req, id, "Triage", "Valutazione");
  await call(admin.req, "PATCH", `/api/v1/demand/requests/${id}`, {
    estimate_low_cents: 2_000_000,
    estimate_high_cents: 3_000_000,
  });
  await advance(admin.req, id, "Prioritizzazione");
  const year = freshYear();
  const fy = await call<{ id: string }>(admin.req, "POST", "/api/v1/finance/fiscal-years", {
    name: uniq("ES"),
    start_date: `${year}-01-01`,
    end_date: `${year}-12-31`,
  });
  const ov = await call<{ categories: { id: string; code: string }[] }>(admin.req, "GET", "/api/v1/finance/overview");
  const cons = ov.categories.find((c) => c.code === "CONS")!.id;
  const b = await call<{ id: string }>(admin.req, "POST", "/api/v1/finance/budgets", {
    element: key,
    fiscal_year_id: fy.id,
    lines: [{ cost_category_id: cons, amount_cents: 2_500_000 }],
  });

  await login(page, "admin");
  await page.goto(`/e/${key}?scheda=sintesi`);
  await expect(page.getByTestId("budget-non-approvato")).toContainText("Budget non approvato.");
  await expect(page.getByTestId("budget-non-approvato")).toContainText("ancora in bozza");
  // Il blocco porta al budget; il controllo del processo si vede (senza cambiarlo: il tenant è condiviso).
  await expect(page.getByRole("button", { name: "Apri il budget" }).first()).toBeVisible();
  const check = page.getByTestId("controllo-budget");
  await check.locator("summary").first().click();
  await expect(check).toContainText("controlla il budget prima di «Chiedi l'approvazione»");
  await expect(check.getByRole("radio", { name: "Serve il budget approvato" })).toBeChecked();
  // L'amministratore non è respinto: «Chiedi l'approvazione» resta attivo d'ufficio, con l'avviso
  // (engine/ufficio.go); senza cliccarlo, il tenant è condiviso. Chi non amministra lo trova disabilitato.
  await expect(page.getByRole("button", { name: "Chiedi l'approvazione" })).toBeEnabled();
  await expect(page.getByTestId("passaggio-scavalca").first()).toContainText("d'ufficio");
  await expectNoHorizontalScroll(page);

  // G6: inviato, lo sponsor (senza la finanza) ne vede le righe dal «Da fare».
  await call(admin.req, "POST", `/api/v1/finance/budgets/${b.id}/submit`);
  await admin.req.dispose();
  await page.context().clearCookies();
  await login(page, "sponsor");
  await page.goto(`/e/${key}?scheda=approvazioni`);
  const panel = page.getByTestId("budget-in-decisione").first();
  await panel.getByRole("button", { name: "Vedi le righe del budget" }).click();
  await expect(panel.getByRole("table")).toContainText("25.000 €");
  await expect(panel).toContainText("prima versione");
});
