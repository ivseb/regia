// Governo dei progetti (simulazione «Voltaria»): scadenza passata senza date di piano, change request
// con nuova scadenza e nuovo budget, date scritte a mano, conferme prima di fissare la baseline e di
// pianificare, link alle tolleranze solo a chi modifica il piano. Gli screenshot (1400 e 375 px) vanno
// in test.info().outputPath e si guardano a occhio.
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, memberId, uniq } from "../fixtures";

type Item = { id: string; key: string };

async function foto(page: Page, nome: string) {
  for (const [w, h, tag] of [
    [1400, 1000, "1400"],
    [375, 900, "375"],
  ] as const) {
    await page.setViewportSize({ width: w, height: h });
    await expectNoHorizontalScroll(page);
    await page.screenshot({ path: test.info().outputPath(`${nome}-${tag}.png`), fullPage: true });
  }
  await page.setViewportSize({ width: 1400, height: 1000 });
}

test("scadenza passata senza date di piano: rosso, con i giorni di ritardo", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Scaduto"),
    template: "agile",
    no_phases: true,
    deadline: "2026-01-15",
  });
  await call(req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: "Da pianificare",
    delivery_mode: "agile",
  });
  await login(page, "admin");
  await page.goto(`/e/${p.key}?scheda=panoramica`);
  const semaforo = page.getByTestId("semaforo");
  await expect(semaforo).toContainText("Rosso");
  await expect(page.getByTestId("motivo-scadenza-passata")).toContainText(
    "La scadenza è già passata e il piano non ha date",
  );
  await expect(page.getByText(/giorni? lavorativ[oi] oltre|oltre la scadenza/i).first()).toBeVisible();
  await foto(page, "scadenza-passata");
  await req.dispose();
});

test("la change request chiede nuova scadenza e nuovo budget; il motivo si legge in Panoramica", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Variazione"),
    template: "agile",
    no_phases: true,
    deadline: "2031-11-28",
  });
  await call(req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: "Sviluppo",
    delivery_mode: "agile",
    start: "2031-11-03",
    end: "2031-11-14",
  });
  await call(req, "POST", `/api/v1/projects/${p.key}/baselines`, { note: "e2e" });
  await login(page, "admin");
  await page.goto(`/progetti/${p.key}/piano`);
  await page.getByRole("button", { name: "Apri una change request (variazione)" }).click();
  const form = page.getByRole("form", { name: "Apri una change request (variazione)" });
  await form.getByLabel("Motivo della variazione").fill("Seconda finanziaria e fine lavori al 22 gennaio");
  await form.getByLabel("Nuova scadenza (facoltativa)").fill("2032-01-22");
  await form.getByLabel("Nuovo budget (facoltativo)").fill("50000");
  await foto(page, "cr-modulo");
  await form.getByRole("button", { name: "Invia la change request" }).click();
  const cr = page.getByTestId("change-request").first();
  await expect(cr.getByTestId("cr-motivo")).toContainText("Seconda finanziaria e fine lavori al 22 gennaio");
  await expect(cr.getByTestId("cr-scadenza")).toContainText("Scadenza: dal");
  await expect(cr.getByTestId("cr-scadenza")).toContainText("22");
  await expect(cr.getByTestId("cr-budget")).toContainText("Budget:");
  await expect(cr.getByTestId("cr-budget")).toContainText("Il budget si aggiorna con una revisione in Finanza");
  await foto(page, "cr-scheda");

  await page.goto(`/e/${p.key}?scheda=panoramica`);
  const box = page.getByTestId("panoramica-change-request");
  await expect(box.getByTestId("panoramica-cr-motivo")).toContainText(
    "Seconda finanziaria e fine lavori al 22 gennaio",
  );
  await expect(box.getByTestId("cr-scadenza")).toContainText("Scadenza");
  await foto(page, "cr-panoramica");
  await req.dispose();
});

test("date del work package scritte a mano, anche nel passato; «Pianifica» chiede conferma", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Date a mano"),
    template: "agile",
    no_phases: true,
  });
  const a = await call<Item>(req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: "Analisi",
    delivery_mode: "agile",
  });
  await call(req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: "Sviluppo",
    delivery_mode: "agile",
  });
  await login(page, "admin");

  // Le date della parte stanno nel suo piano.
  await page.goto(`/e/${a.key}?scheda=piano`);
  const dates = page.getByTestId("date-voce");
  await dates.getByLabel("Inizio").fill("2020-01-06");
  await dates.getByLabel("Fine").fill("2020-01-17");
  await dates.getByRole("button", { name: "Salva le date" }).click();
  await expect
    .poll(async () => {
      const plan = await call<{ items: { key: string; start: string | null; end: string | null }[] }>(
        req,
        "GET",
        `/api/v1/projects/${p.key}/plan`,
      );
      const got = plan.items.find((i) => i.key === a.key)!;
      return [got.start, got.end];
    })
    .toEqual(["2020-01-06", "2020-01-17"]);
  await dates.getByLabel("Fine").fill("2020-01-02");
  await expect(dates).toContainText("La fine è prima dell'inizio");
  await foto(page, "date-voce");

  // «Pianifica le voci senza date»: un solo work package è ancora senza date.
  await page.goto(`/progetti/${p.key}/piano`);
  await page.getByTestId("piano-auto").click();
  await expect(page.getByTestId("piano-auto-conferma")).toContainText("Darò le date a 1 voce");
  // Sul telefono «Pianifica» non c'è (il piano è un elenco di sola lettura): si guarda solo a 1400 px. Lo screenshot è della sola
  // finestra: quello a pagina intera ridimensiona il viewport e chiude la domanda.
  await page.screenshot({ path: test.info().outputPath("pianifica-conferma-1400.png") });
  await page.getByTestId("piano-auto-si").click();
  await expect(page.getByTestId("piano-auto")).toHaveCount(0);
  await req.dispose();
});

test("«Fissa la baseline» chiede conferma e si può annullare", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Conferma baseline"),
    template: "agile",
    no_phases: true,
  });
  await call(req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: "Sviluppo",
    delivery_mode: "agile",
    start: "2031-11-03",
    end: "2031-11-14",
  });
  await login(page, "admin");
  await page.goto(`/progetti/${p.key}/piano`);
  const panel = page.getByRole("region", { name: "Baseline e change request" });
  await panel.getByRole("button", { name: "Fissa la baseline" }).click();
  await expect(panel.getByTestId("baseline-fissa-conferma")).toContainText("Il piano di oggi diventa il riferimento");
  await foto(page, "baseline-conferma");
  await panel.getByRole("button", { name: "Annulla" }).click();
  await expect(panel.getByText(/non ha ancora una baseline/)).toBeVisible();
  const plan = await call<{ baseline: unknown }>(req, "GET", `/api/v1/projects/${p.key}/plan`);
  expect(plan.baseline).toBeNull();
  await req.dispose();
});

test("lo sponsor con la sola lettura non vede il link alle tolleranze", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Solo lettura"),
    template: "agile",
    no_phases: true,
  });
  await call(req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: "Sviluppo",
    delivery_mode: "agile",
    start: "2031-11-03",
    end: "2031-11-14",
  });
  await call(req, "PUT", `/api/v1/elements/${p.key}/stakeholders/sponsor`, {
    reason: "prova",
    member_id: await memberId(req, "Marta Ferri"),
  });
  await login(page, "sponsor");
  await page.goto(`/progetti/${p.key}/piano`);
  await expect(page.getByTestId("tolleranze-progetto")).toBeVisible();
  await expect(page.getByRole("button", { name: "Cambia le tolleranze del progetto" })).toHaveCount(0);
  await login(page, "admin");
  await page.goto(`/progetti/${p.key}/piano`);
  await expect(page.getByRole("button", { name: "Cambia le tolleranze del progetto" })).toBeVisible();
  await req.dispose();
});
