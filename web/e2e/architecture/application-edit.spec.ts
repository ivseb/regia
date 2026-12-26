// L'applicazione si modifica dalla scheda, una voce alla volta, con i dati come scelta guidata; le azioni della
// continuità aprono la voce giusta; i fornitori
// ICT si vedono e si collegano dalla scheda; l'elenco delle applicazioni mostra codice, team owner
// e criticità; chi gestisce un incidente con dati personali vede la scadenza del Garante.
// Le regole (permessi della continuità, import senza doppioni, migrazione, avviso al DPO) le provano
// internal/itest/architecture_application_edit_test.go, architecture_application_data_test.go e grc_incident_breach_view_test.go.
import { test, expect, type Locator } from "@playwright/test";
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
  await page.goto(`/e/${app.key}`);
  const box = page.getByTestId("application-facts");
  /** Apre una voce, la cambia e la salva: ognuna si salva da sola. */
  const change = async (id: string, edit: (fact: Locator) => Promise<void>, shows: string) => {
    const fact = box.locator(`[data-fact="${id}"]`);
    await fact.getByRole("button", { name: /^Cambia/ }).click();
    await edit(fact);
    await fact.getByRole("button", { name: "Salva" }).click();
    await expect(fact.getByRole("button", { name: "Salva" })).toHaveCount(0);
    await expect(fact).toContainText(shows);
  };
  const code = `PAY${stamp}`.slice(0, 12);
  await change("code", (f) => f.getByRole("textbox", { name: "Codice" }).fill(code), code);
  await change("criticality", (f) => scegli(f.getByRole("combobox", { name: "Criticità" }), "Alta"), "alta");
  await change("critical", (f) => scegli(f.getByRole("combobox"), "Sì"), "Sì");
  await change(
    "data",
    async (f) => {
      const dati = f.getByRole("group", { name: "Dati trattati" });
      await dati.getByLabel(/^Personali/).check();
      await dati.getByLabel(/^Finanziari/).check();
      // «Nessuno di questi» toglie gli altri, e viceversa.
      await dati.getByLabel(/^Nessuno di questi/).check();
      await expect(dati.getByLabel(/^Personali/)).not.toBeChecked();
      await dati.getByLabel(/^Personali/).check();
      await dati.getByLabel(/^Finanziari/).check();
      await expect(dati.getByLabel(/^Nessuno di questi/)).not.toBeChecked();
    },
    "Personali, Finanziari",
  );
  await change("hosting", (f) => f.getByRole("combobox", { name: "Dove gira" }).fill("cloud UE"), "cloud UE");
  await change(
    "rto",
    async (f) => {
      await f.getByRole("textbox").fill("4");
      await scegli(f.getByRole("combobox"), "ore");
    },
    "4 h",
  );
  await change(
    "rpo",
    async (f) => {
      await f.getByRole("textbox").fill("30");
      await scegli(f.getByRole("combobox"), "minuti");
    },
    "30 min",
  );
  const saved = await call(admin, "GET", `/api/v1/architecture/applications?q=${code}`);
  expect(saved.items[0]).toMatchObject({
    code,
    criticality: "high",
    supports_critical_function: true,
    data_classification: "personal, financial",
    hosting: "cloud UE",
    rto_minutes: 240,
    rpo_minutes: 30,
  });

  // L'RTO si toglie lasciando il campo vuoto.
  await change("rto", (f) => f.getByRole("textbox").fill(""), "Non indicato");

  // I fornitori ICT li collega chi gestisce i rischi ICT: finché non ce ne sono, all'architetto la sezione non si mostra.
  await expect(page.getByRole("region", { name: "Fornitori ICT" })).toHaveCount(0);
});

test("dalla continuità «Dichiara l'RTO» apre il modulo sul campo; i fornitori si collegano dalla scheda; telefono", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req: admin } = await apiAs(playwright, baseURL!, "admin");
  const app = await call(admin, "POST", "/api/v1/architecture/applications", {
    name: uniq("Sportello"),
    data_classification: "personal",
  });
  const prov = await call(admin, "POST", "/api/v1/ict/providers", {
    name: uniq("Hosting Srl"),
    legal_name: "Hosting S.r.l.",
  });

  await login(page, "admin");
  // Il collegamento dell'azione «Dichiara l'RTO» (continuityModel.ts, actionLink).
  await page.goto(`/e/${app.key}?tab=details#modifica-rto`);
  const facts = page.getByTestId("application-facts");
  const rto = facts.locator('[data-fact="rto"]');
  await expect(rto.getByRole("textbox")).toBeFocused();
  await expect(page).not.toHaveURL(/#modifica/); // l'ancora si consuma
  await rto.getByRole("button", { name: "Annulla" }).click();

  const providers = page.getByRole("region", { name: "Fornitori ICT" });
  await scegli(providers.getByRole("combobox", { name: "Scegli un fornitore" }), new RegExp(prov.name), {
    cerca: "Hosting",
  });
  await providers.getByRole("button", { name: "Collega" }).click();
  await expect(providers.getByRole("link", { name: prov.key })).toBeVisible();

  await page.setViewportSize({ width: 375, height: 800 });
  const data = facts.locator('[data-fact="data"]');
  await data.getByRole("button", { name: /^Cambia/ }).click();
  await expect(data.getByRole("group", { name: "Dati trattati" })).toBeVisible();
  await expectNoHorizontalScroll(page);
});

test("elenco delle applicazioni: codice, team owner e criticità al posto dell'assegnatario", async ({ page }) => {
  await login(page, "arch");
  await page.goto("/lists/applications");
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
    data_classification: "personal, special",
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
