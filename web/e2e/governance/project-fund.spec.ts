// Il fondo per i progetti, dalla pagina che lo crea al progetto che ne usa i soldi: Finanza divide l'anno tra reparti e fondo,
// una richiesta grande chiede i soldi al fondo su due anni, nella campagna le richieste competono per quei soldi, e il
// progetto che li riceve li usa una rata alla volta. In un'organizzazione nuova, perché fondi e periodi valgono per tutti.
import { test, expect, type APIRequestContext } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, scegli } from "../fixtures";
import { axeSevere, newOrganization } from "../sdlc-regulated-helpers";

test.use({ bypassCSP: true, actionTimeout: 15_000 });

/** Il budget di una richiesta o di un progetto, scritto via API: quanto quest'anno e quanto il prossimo. */
async function writeBudget(req: APIRequestContext, key: string, year: string, now: number, later = 0) {
  const { categories } = await call<{ categories: { id: string; code: string }[] }>(
    req,
    "GET",
    "/api/v1/finance/overview",
  );
  return call<{ budget: { id: string } }>(req, "PUT", `/api/v1/demand/requests/${key}/budget`, {
    fiscal_year_id: year,
    action: "save",
    lines: [
      {
        cost_category_id: categories[0].id,
        amount_cents: now,
        later: later ? [{ offset: 1, amount_cents: later }] : [],
      },
    ],
  });
}

async function approve(req: APIRequestContext, key: string, budget: string) {
  await call(req, "POST", `/api/v1/finance/budgets/${budget}/submit`);
  await sign(req, key);
}

/** Firma tutto ciò che sulla richiesta aspetta una firma. */
async function sign(req: APIRequestContext, key: string) {
  for (;;) {
    const el = await call<{ approvals: { status: string; steps: { id: string; decision: string }[] }[] }>(
      req,
      "GET",
      `/api/v1/elements/${key}`,
    );
    const step = el.approvals.find((a) => a.status === "pending")?.steps.find((s) => s.decision === "pending");
    if (!step) return;
    await call(req, "POST", `/api/v1/approvals/steps/${step.id}/decision`, { decision: "approved", comment: "Sì" });
  }
}

test("il fondo per i progetti: anno diviso, richiesta su due anni, gara e rate del progetto", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(150_000);
  const shot = (name: string) => page.screenshot({ path: test.info().outputPath(`${name}.png`), fullPage: true });
  const first = await apiAs(playwright, baseURL!, "admin");
  const org = await newOrganization(first.req);
  await first.req.dispose();
  const { req, me } = await apiAs(playwright, baseURL!, "admin", org.slug);
  const unit = await call<{ id: string }>(req, "POST", "/api/v1/org/units", { name: "Clienti", kind: "department" });
  const year = await call<{ id: string }>(req, "POST", "/api/v1/finance/fiscal-years", {
    name: "2031",
    start_date: "2031-01-01",
    end_date: "2031-12-31",
    envelope_cents: 100_000_000,
  });

  // Finanza: il fondo accanto ai reparti, e i periodi in cui arrivano le rate.
  await login(page, "admin", org.slug);
  await page.goto("/budget");
  const form = page.getByTestId("dividi-anno");
  await form.getByLabel(/Budget dell'anno/).fill("1.500.000");
  await form.getByRole("button", { name: "Crea un fondo" }).click();
  await expect(form.getByLabel("Nome del fondo")).toHaveValue("Fondo progetti");
  await form.getByLabel("Proponi il fondo alle richieste che costano più di").fill("50.000");
  await form.getByRole("button", { name: "Crea un fondo" }).click();
  const fund = form.locator('[data-fund="Fondo progetti"]');
  await expect(fund).toContainText(/sopra 50\.000\s€/);
  // Gli importi già scritti restano mentre il fondo si crea.
  await expect(form.getByLabel(/Budget dell'anno/)).toHaveValue("1.500.000");
  await form.getByLabel(/Clienti/).fill("400.000");
  await fund.getByRole("textbox").fill("1.100.000");
  await expect(form.getByTestId("non-assegnati")).toContainText("tutto il budget è diviso");
  for (const n of [1, 2, 3]) {
    await form.getByRole("button", { name: "Aggiungi un periodo" }).click();
    await expect(form.getByLabel(`Fine del ${n}° periodo`)).toBeVisible();
  }
  // Ogni periodo va da un giorno a un altro, scelti da chi gestisce; si salva da solo quando si esce dalle date.
  const release = form.getByTestId("periodi-sblocco");
  await expect(release).toContainText("Periodi di sblocco del 2031");
  await release.getByLabel("Fine del 3° periodo").fill("2031-02-10");
  await expect(release.getByRole("alert")).toContainText("La fine viene prima dell'inizio");
  await release.getByLabel("Inizio del 3° periodo").fill("2031-09-10");
  await release.getByLabel("Fine del 3° periodo").fill("2031-10-05");
  await release.getByLabel("Fine del 3° periodo").press("Enter");
  await expect(release.getByRole("status")).toContainText("Salvato");
  await expect(form.getByLabel(/Budget dell'anno/)).toHaveValue("1.500.000");
  await shot("1-anno");
  expect(await axeSevere(page)).toEqual([]);
  await form.getByRole("button", { name: /^Assegna/ }).click();
  await expect(page.getByTestId("aree-anno").locator('[data-area="Fondo progetti"]')).toContainText(/1\.100\.000/);
  await shot("2-anno-assegnato");

  // La campagna nasce in gara per il fondo; tre richieste grandi e una piccola.
  const campaign = await call<{ id: string }>(req, "POST", "/api/v1/demand/campaigns", {
    fiscal_year_id: year.id,
    title: "Campagna 2031",
    phases: [{ key: "collect", label: "Raccolta idee", starts_on: "2030-09-01", ends_on: "2030-10-31" }],
  });
  await call(req, "PATCH", `/api/v1/demand/campaigns/${campaign.id}`, { hold_budgets: true });
  await call(req, "POST", `/api/v1/demand/campaigns/${campaign.id}/open`);
  const titles = ["Rinnovo dell'app", "Sinistri a distanza", "Archivio digitale", "Accessibilità del portale"];
  const keys: string[] = [];
  for (const title of titles) {
    const r = await call<{ id: string; key: string }>(req, "POST", "/api/v1/demand/requests", {
      title,
      description: "Serve a chi lavora con i clienti.",
      requesting_unit_id: unit.id,
    });
    await call(req, "POST", `/api/v1/elements/${r.id}/transitions`, { to: "Inviata" });
    keys.push(r.key);
  }
  await call(req, "POST", `/api/v1/demand/campaigns/${campaign.id}/candidates`, { refs: keys });
  await writeBudget(req, keys[1], year.id, 60_000_000);
  await writeBudget(req, keys[2], year.id, 50_000_000);
  await writeBudget(req, keys[3], year.id, 3_000_000);

  // La richiesta: costa più della soglia, quindi si propone il fondo; l'anno dopo si aggiunge da qui.
  await page.goto(`/e/${keys[0]}?tab=details`);
  const sheet = page.getByRole("form", { name: "Budget 2031" });
  await sheet.getByRole("button", { name: "Aggiungi il 2032" }).click();
  await scegli(sheet.getByRole("combobox", { name: "Per che cosa" }), /Consulenz/);
  await sheet.getByLabel(/2031/).first().fill("20.000");
  const payer = sheet.getByTestId("chi-paga");
  await expect(payer.getByRole("radio", { name: /Clienti/ })).toBeChecked();
  await sheet.getByLabel(/2031/).first().fill("200.000");
  await sheet.getByLabel(/2032/).first().fill("150.000");
  await expect(payer.getByRole("radio", { name: /Fondo progetti/ })).toBeChecked();
  await expect(payer).toContainText("Campagna 2031");
  await shot("3-richiesta");
  await page.setViewportSize({ width: 375, height: 812 });
  await expectNoHorizontalScroll(page);
  await shot("3-richiesta-375");
  await page.setViewportSize({ width: 1400, height: 900 });
  expect(await axeSevere(page)).toEqual([]);
  await sheet.getByRole("button", { name: "Salva la bozza" }).click();
  await expect(sheet.getByText("Bozza salvata.")).toBeVisible();

  // La gara: tre richieste per 1.300.000 €, il fondo ne ha 1.100.000. La piccola la paga il reparto.
  await page.goto(`/campaigns/${campaign.id}`);
  await page.getByTestId("scheda-censimento").click();
  await expect(page.getByRole("heading", { name: "Chi riceve i soldi di «Fondo progetti»" })).toBeVisible();
  const row = (title: string) => page.locator(`[data-testid="riga-censimento"][data-title="${title}"]`);
  await expect(page.getByTestId("riga-censimento")).toHaveCount(3);
  await expect(page.getByTestId("paga-il-reparto")).toContainText("Accessibilità del portale");
  await expect(page.getByTestId("linea-plafond")).toBeVisible();
  await expect(page.getByTestId("cifra-chiesto")).toContainText(/1\.300\.000/);
  await shot("4-gara");
  // Dandone meno a una ci stanno tutte, e si scrive che cosa resta fuori.
  await row("Sinistri a distanza").getByLabel("Proposta per Sinistri a distanza", { exact: true }).fill("400.000");
  await row("Sinistri a distanza").getByLabel("Proposta per Sinistri a distanza", { exact: true }).blur();
  await expect(page.getByTestId("linea-plafond")).toHaveCount(0);
  await expect(page.getByTestId("cifra-resta")).toContainText(/^Ancora libero\s*0\s€/);
  await row("Sinistri a distanza").getByLabel("Che cosa resta fuori").fill("Le perizie video");
  await row("Sinistri a distanza").getByLabel("Che cosa resta fuori").blur();
  // A zero è «non ora», e i soldi tornano liberi.
  await row("Archivio digitale").getByLabel("Proposta per Archivio digitale", { exact: true }).fill("0");
  await row("Archivio digitale").getByLabel("Proposta per Archivio digitale", { exact: true }).blur();
  await expect(row("Archivio digitale")).toContainText("Non ora");
  await row("Archivio digitale").getByLabel("Perché non ora").fill("Aspetta il nuovo archivio");
  await row("Archivio digitale").getByLabel("Perché non ora").blur();
  await expect(page.getByTestId("cifra-resta")).toContainText(/500\.000/);
  await expect
    .poll(async () => {
      const c = await call<{ items: { note: string }[] }>(req, "GET", `/api/v1/demand/campaigns/${campaign.id}/census`);
      return c.items.filter((i) => i.note).length;
    })
    .toBe(2);
  await expect(page.getByTestId("barra-plafond")).toContainText("600 k€ proposti su 1,1 M€");
  await page.reload();
  await page.getByTestId("scheda-censimento").click();
  await expect(row("Sinistri a distanza").getByLabel("Che cosa resta fuori")).toHaveValue("Le perizie video");
  await shot("5-gara-discussa");
  expect(await axeSevere(page)).toEqual([]);
  await page.setViewportSize({ width: 375, height: 812 });
  await expectNoHorizontalScroll(page);
  await shot("5-gara-375");
  await page.setViewportSize({ width: 1400, height: 900 });

  // Il progetto: 200.000 € quest'anno a rate, 150.000 € promessi per il prossimo.
  const project = await call<{ key: string }>(req, "POST", "/api/v1/projects", { title: "App", template: "mixed" });
  await call(req, "PUT", `/api/v1/elements/${project.key}/stakeholders/sponsor`, {
    member_id: me.active_tenant!.member_id,
  });
  const { budget } = await writeBudget(req, project.key, year.id, 20_000_000, 15_000_000);
  await approve(req, project.key, budget.id);
  await page.goto(`/projects/${project.key}`);
  const money = page.getByTestId("soldi-del-progetto");
  await expect(money).toContainText("Approvati da: Fondo progetti");
  await expect(money).toContainText("Promesso, da confermare");
  await expect(money.locator('[data-installment="3"]')).toContainText("10 settembre – 5 ottobre");
  await money.getByLabel("Importo della 3ª rata").fill("50.000");
  await expect(money).toContainText(/Mancano 16\.\d+(,\d+)?\s€|€ oltre/);
  await expect(money.getByRole("button", { name: "Sblocca" })).toBeDisabled();
  await money.getByLabel("Importo della 1ª rata").fill("80.000");
  await money.getByLabel("Importo della 2ª rata").fill("70.000");
  await expect(money).toContainText(/Le rate coprono i 200\.000\s€/);
  await money.getByRole("button", { name: "Salva le rate" }).click();
  await expect(money.getByRole("button", { name: "Salva le rate" })).toHaveCount(0);
  // Prima di sbloccare si legge che il lavoro non è ancora cominciato; non ferma.
  await expect(money.getByTestId("prima-di-sbloccare")).toContainText("Il progetto non è ancora partito.");
  await money.getByRole("button", { name: "Sblocca" }).click();
  await expect(money).toContainText(/Il progetto può usare 80\.000\s€ su 200\.000\s€/);
  await expect(money.locator('[data-installment="1"]')).toContainText("Sbloccata il");
  await shot("6-progetto");
  expect(await axeSevere(page)).toEqual([]);
  await page.setViewportSize({ width: 375, height: 812 });
  await expectNoHorizontalScroll(page);
  await shot("6-progetto-375");
  await page.setViewportSize({ width: 1400, height: 900 });

  // L'anno dopo: i soldi promessi si confermano o si tolgono prima di darne ad altri.
  await call(req, "POST", "/api/v1/finance/fiscal-years", {
    name: "2032",
    start_date: "2032-01-01",
    end_date: "2032-12-31",
    envelope_cents: 150_000_000,
  });
  const { items } = await call<{ items: { id: string; fiscal_year: string }[] }>(req, "GET", "/api/v1/budget/periods");
  await page.goto(`/budget?period=${items.find((p) => p.fiscal_year === "2032")!.id}`);
  await expect(page.getByRole("heading", { name: "Già promessi" })).toBeVisible();
  await expect(page.getByTestId("gara-nuova")).toContainText(/150\.000/);
  await expect(page.getByLabel("Fine del 3° periodo")).toHaveValue("2032-10-05");
  await shot("7-anno-dopo");
  expect(await axeSevere(page)).toEqual([]);
});

test("il fondo entra in un anno già diviso, con un budget del reparto che aspetta la firma", async ({
  page,
  playwright,
  baseURL,
}) => {
  const first = await apiAs(playwright, baseURL!, "admin");
  const org = await newOrganization(first.req);
  await first.req.dispose();
  const { req, me } = await apiAs(playwright, baseURL!, "admin", org.slug);
  const division = await call<{ id: string }>(req, "POST", "/api/v1/org/units", {
    name: "Direzione Clienti",
    kind: "division",
  });
  const unit = await call<{ id: string }>(req, "POST", "/api/v1/org/units", {
    name: "Clienti",
    kind: "department",
    parent_id: division.id,
  });
  const year = await call<{ id: string }>(req, "POST", "/api/v1/finance/fiscal-years", {
    name: "2031",
    start_date: "2031-01-01",
    end_date: "2031-12-31",
    envelope_cents: 150_000_000,
  });
  const { items } = await call<{ items: { id: string }[] }>(req, "GET", "/api/v1/budget/periods");
  await call(req, "PUT", `/api/v1/budget/periods/${items[0].id}/areas`, {
    areas: [
      { org_unit_id: division.id, amount_cents: 37_000_000 },
      { org_unit_id: unit.id, amount_cents: 37_000_000 },
    ],
    assign: true,
  });
  await call(req, "PUT", "/api/v1/budget/settings", { transfer_threshold_cents: 1_000_000 });
  const dem = await call<{ id: string; key: string }>(req, "POST", "/api/v1/demand/requests", {
    title: "App per i clienti",
    description: "Serve a chi lavora con i clienti.",
    requesting_unit_id: unit.id,
    sponsor_id: me.active_tenant!.member_id,
  });
  await call(req, "POST", `/api/v1/elements/${dem.id}/transitions`, { to: "Inviata" });
  const { budget } = await writeBudget(req, dem.key, year.id, 35_000_000);
  await call(req, "POST", `/api/v1/finance/budgets/${budget.id}/submit`);

  await login(page, "admin", org.slug);
  await page.goto("/budget");
  await page.getByRole("button", { name: "Cambia gli importi" }).click();
  const form = page.getByTestId("dividi-anno");
  await form.getByRole("button", { name: "Crea un fondo" }).click();
  await form.getByLabel("Proponi il fondo alle richieste che costano più di").fill("50.000");
  await form.getByRole("button", { name: "Crea un fondo" }).click();
  // La riga del fondo arriva dal server: incollando prima, il suo nome non sarebbe riconosciuto.
  await expect(form.getByText("Fondo progetti", { exact: true })).toBeVisible();
  await form.getByRole("button", { name: "Incolla da Excel" }).click();
  await form.getByLabel("Righe copiate dal foglio").fill("Clienti;60.000\nFondo progetti;1.440.000");
  await form.getByRole("button", { name: "Riporta nella tabella" }).click();
  await expect(form.getByTestId("non-assegnati")).toContainText("tutto il budget è diviso");
  // Si toglie più della soglia, ma nessuno ha ancora usato i soldi dell'anno: la divisione si rifà, e la pagina lo dice prima.
  await expect(form.getByTestId("tagli-grandi")).toContainText(/Togli più di 10\.000\s€ a: Direzione Clienti, Clienti/);
  await page.screenshot({ path: test.info().outputPath("8-divisione-rifatta.png"), fullPage: true });
  await form.getByRole("button", { name: "Salva la nuova divisione" }).click();
  await expect(page.getByTestId("aree-anno").locator('[data-area="Fondo progetti"]')).toContainText(/1\.440\.000/);

  // La direzione valeva quanto il suo reparto, quindi lo ha seguito.
  await expect(page.getByTestId("aree-anno").locator('[data-area="Direzione Clienti"]')).toContainText(/60\.000/);

  // Il budget in attesa si ritira anche dalle approvazioni: da lì si arriva alla bozza, già da scrivere, e si rimanda al fondo.
  await page.goto(`/e/${dem.key}?tab=details`);
  await expect(page.getByRole("button", { name: "Ritira il budget per correggerlo" })).toBeVisible();
  await page.goto(`/e/${dem.key}?tab=approvals`);
  await page.getByRole("button", { name: "Ritira il budget per correggerlo" }).click();
  await page.getByLabel("Perché la ritiri (resta nella storia)").fill("Lo paga il fondo");
  await page.getByRole("button", { name: "Ritira", exact: true }).click();
  const again = page.getByTestId("budget-da-correggere");
  await expect(again).toContainText("Il budget è tornato in bozza");
  await page.screenshot({ path: test.info().outputPath("8-da-correggere.png"), fullPage: true });
  await again.getByRole("button", { name: "Correggi il budget" }).click();
  const sheet = page.getByRole("form", { name: "Budget 2031" });
  await expect(sheet).toContainText("Ritirato: Lo paga il fondo");
  await expect(sheet).toBeInViewport();
  await sheet.getByRole("radio", { name: /Fondo progetti/ }).check();
  await page.screenshot({ path: test.info().outputPath("8-ritirato.png"), fullPage: true });
  await sheet.getByRole("button", { name: "Manda in approvazione" }).click();
  await expect(page.getByTestId("budget-richiesta")).toContainText("Dal budget di Fondo progetti.");
  // Rimandato il budget, la vecchia approvazione ritirata non invita più a correggerlo.
  await page.goto(`/e/${dem.key}?tab=approvals`);
  await expect(page.getByRole("button", { name: "Ritira il budget per correggerlo" })).toBeVisible();
  await expect(again).toHaveCount(0);

  // Approvato il primo budget, oltre la soglia non si taglia più: la pagina lo dice prima di salvare e indica dove spostare.
  await sign(req, dem.key);
  await page.goto("/budget");
  await page.getByRole("button", { name: "Cambia gli importi" }).click();
  await form
    .getByRole("textbox", { name: /: Clienti|Clienti$/ })
    .last()
    .fill("10.000");
  await expect(form.getByTestId("tagli-grandi")).toContainText("Porta qui altri soldi");
  await expect(form.getByRole("button", { name: "Salva gli importi" })).toBeDisabled();
  await form.getByRole("button", { name: "Annulla" }).click();
  await page.locator('[data-fund="Fondo progetti"]').getByRole("button", { name: "Porta qui altri soldi" }).click();
  const move = page.getByRole("form", { name: "Porta qui altri soldi" });
  await scegli(move.getByRole("combobox", { name: "Da" }), /^Clienti/);
  await move.getByLabel("Quanto").fill("5.000");
  await move.getByRole("button", { name: "Sposta" }).click();
  await expect(page.getByTestId("aree-anno").locator('[data-area="Fondo progetti"]')).toContainText(/1\.445\.000/);
  await page.screenshot({ path: test.info().outputPath("9-porta-soldi.png"), fullPage: true });
});
