// Seconda ondata di correzioni di usabilità, 2A: l'applicazione si modifica dalla scheda (B2) con i dati
// come scelta guidata (G32); le azioni della continuità aprono il modulo sul campo giusto; i fornitori
// ICT si vedono e si collegano dalla scheda (F19); l'elenco delle applicazioni mostra codice, team owner
// e criticità (F22); chi gestisce un incidente con dati personali vede la scadenza del Garante (G33).
// Le regole (permessi della continuità, import senza doppioni, migrazione, avviso al DPO) le provano
// internal/itest/applicazione_modifica_test.go, dati_applicazione_test.go e violazione_incidente_test.go.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, scegli, uniq } from "../fixtures";

test("l'architetto modifica l'applicazione dalla scheda: codice, criticità, dati, hosting, RTO e RPO", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req: admin } = await apiAs(playwright, baseURL!, "admin");
  const stamp = Date.now().toString(36).toUpperCase();
  const name = uniq("Area pagamenti");
  const app = await call(admin, "POST", "/api/v1/architecture/applications", {
    name,
    code: `PAG${stamp}`.slice(0, 12),
    criticality: "media",
  });

  await login(page, "arch");
  await page.goto(`/e/${app.key}?scheda=dettagli`);
  const block = page.getByRole("region", { name: "Applicazione", exact: true });
  await block.getByRole("button", { name: "Modifica" }).click();
  const form = page.getByRole("form", { name: "Modifica l'applicazione" });
  const code = `PAY${stamp}`.slice(0, 12);
  await form.getByLabel("Codice").fill(code);
  await scegli(form.getByRole("combobox", { name: "Criticità" }), "Alta");
  await form.getByLabel("Supporta una funzione critica o importante (DORA)").check();
  const dati = form.getByRole("group", { name: "Dati trattati" });
  await dati.getByLabel(/^Personali/).check();
  await dati.getByLabel(/^Finanziari/).check();
  // «Nessuno di questi» toglie gli altri, e viceversa.
  await dati.getByLabel(/^Nessuno di questi/).check();
  await expect(dati.getByLabel(/^Personali/)).not.toBeChecked();
  await dati.getByLabel(/^Personali/).check();
  await dati.getByLabel(/^Finanziari/).check();
  await expect(dati.getByLabel(/^Nessuno di questi/)).not.toBeChecked();
  await form.getByLabel("Hosting").fill("cloud UE");
  await form.getByRole("textbox", { name: "RTO" }).fill("4");
  await form.getByRole("textbox", { name: "RPO" }).fill("30");
  await scegli(form.getByRole("combobox", { name: "RPO" }), "minuti");
  await form.getByRole("button", { name: "Salva" }).click();

  await expect(form).toHaveCount(0);
  await expect(block.getByText("Modifiche salvate.")).toBeVisible();
  await expect(block.getByText(code, { exact: true })).toBeVisible();
  await expect(block.getByText("Personali, Finanziari")).toBeVisible();
  await expect(block.getByText("4 h / 30 min")).toBeVisible();
  const saved = await call(admin, "GET", `/api/v1/architecture/applications?q=${code}`);
  expect(saved.items[0]).toMatchObject({
    code,
    criticality: "high",
    supports_critical_function: true,
    data_classification: "personali, finanziari",
    hosting: "cloud UE",
    rto_minutes: 240,
    rpo_minutes: 30,
  });

  // L'RTO si toglie lasciando il campo vuoto.
  await block.getByRole("button", { name: "Modifica" }).click();
  await form.getByRole("textbox", { name: "RTO" }).fill("");
  await form.getByRole("button", { name: "Salva" }).click();
  await expect(block.getByText("— / 30 min")).toBeVisible();

  // Fornitori ICT della scheda (F19): l'architetto li vede, li collega chi gestisce i rischi ICT.
  await expect(
    page.getByRole("region", { name: "Fornitori ICT" }).getByText("Nessun fornitore ICT collegato."),
  ).toBeVisible();
});

test("dalla continuità «Dichiara l'RTO» apre il modulo sul campo; i fornitori si collegano dalla scheda; telefono", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req: admin } = await apiAs(playwright, baseURL!, "admin");
  const app = await call(admin, "POST", "/api/v1/architecture/applications", {
    name: uniq("Sportello"),
    data_classification: "personali",
  });
  const prov = await call(admin, "POST", "/api/v1/ict/providers", {
    name: uniq("Hosting Srl"),
    legal_name: "Hosting S.r.l.",
  });

  await login(page, "admin");
  // Il collegamento dell'azione «Dichiara l'RTO» (continuityModel.ts, actionLink).
  await page.goto(`/e/${app.key}?scheda=dettagli#modifica-rto`);
  const form = page.getByRole("form", { name: "Modifica l'applicazione" });
  await expect(form).toBeVisible();
  await expect(form.getByRole("textbox", { name: "RTO" })).toBeFocused();
  await expect(page).not.toHaveURL(/#modifica/); // l'ancora si consuma
  await form.getByRole("button", { name: "Annulla" }).click();

  const providers = page.getByRole("region", { name: "Fornitori ICT" });
  await scegli(providers.getByRole("combobox", { name: "Scegli un fornitore" }), new RegExp(prov.name), {
    cerca: "Hosting",
  });
  await providers.getByRole("button", { name: "Collega" }).click();
  await expect(providers.getByRole("link", { name: prov.key })).toBeVisible();

  await page.setViewportSize({ width: 375, height: 800 });
  await page
    .getByRole("region", { name: "Applicazione", exact: true })
    .getByRole("button", { name: "Modifica" })
    .click();
  await expect(form.getByRole("group", { name: "Dati trattati" })).toBeVisible();
  await expectNoHorizontalScroll(page);
});

test("elenco delle applicazioni: codice, team owner e criticità al posto dell'assegnatario", async ({ page }) => {
  await login(page, "arch");
  await page.goto("/elenco/applicazioni");
  const head = page.getByRole("columnheader");
  await expect(head.filter({ hasText: "Team owner" })).toBeVisible();
  await expect(head.filter({ hasText: "Criticità" })).toBeVisible();
  await expect(head.filter({ hasText: "Assegnatario" })).toHaveCount(0);
});

test("incidente con dati personali: chi lo gestisce vede la scadenza del Garante", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req: admin } = await apiAs(playwright, baseURL!, "admin");
  const app = await call(admin, "POST", "/api/v1/architecture/applications", {
    name: uniq("Anagrafe clienti"),
    data_classification: "personali, particolari",
  });
  const inc = await call(admin, "POST", "/api/v1/incidents", {
    title: uniq("Accesso anomalo"),
    impacted: [app.key],
    detected_at: new Date(Date.now() - 3_600_000).toISOString(),
  });

  await login(page, "incidenti");
  await page.goto(`/e/${inc.key}`);
  const band = page.getByTestId("violazione-dati");
  await expect(band).toBeVisible();
  // Finché il DPO non l'ha valutato non c'è nessuna scadenza: la fascia dice che è da valutare.
  await expect(band).toContainText("Incidente su dati personali, da valutare");
  await expect(band).toContainText(app.name);
  await expect(band).toContainText("nessuna scadenza");
  await expect(band.getByRole("timer")).toHaveCount(0);
  await expect(band).toContainText(/Avviso al DPO partito (il |l').+Chiara Russo/);
  // L'incident manager non ha la Vista DPO: il collegamento non c'è.
  await expect(band.getByRole("link", { name: "Apri la vista DPO" })).toHaveCount(0);
});
