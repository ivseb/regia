// Il progetto mostra la fase vera (verifica di usabilità, P1-P4, L2, L3, L6): in testata la fase del piano con il suo
// cancello («Analisi, 1 di 6») e lo stato del ciclo di vita come etichetta; «Avvia l'esecuzione» non è il pulsante in
// evidenza; nel Piano «Fasi e cancelli» sta sopra il Gantt, «Chiedi l'approvazione» c'è solo dove si può, le fasi dopo
// dicono «dopo Analisi»; spegnere il cancello voluto dal modello chiede il perché; l'elenco dei progetti dice da
// quanto aspetta un cancello; i nomi delle fasi nel Gantt non si troncano; sul telefono le fasi sono una lista sola.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, memberId, uniq } from "../fixtures";

test("testata e piano del progetto: la fase del piano, il cancello solo dove serve, il perché per spegnerlo", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Fase vera"),
    template: "waterfall",
  });
  await login(page, "admin");

  // P1: la fase del piano in testata, il ciclo di vita come etichetta, «Avvia l'esecuzione» non in evidenza.
  await page.goto(`/e/${p.key}`);
  const testata = page.getByTestId("fase-progetto");
  await expect(testata).toContainText("Fase del piano:");
  await expect(testata).toContainText("Analisi");
  await expect(testata).toContainText("1 di 6");
  await expect(testata).toContainText("cancello da chiedere");
  await expect(page.getByText("Stato del progetto: In pianificazione")).toBeVisible();
  await expect(page.getByRole("button", { name: "Avvia l'esecuzione" })).not.toHaveClass(/btn-primary/);
  await page.screenshot({ path: test.info().outputPath("testata-1440.png") });

  // P2: «Fasi e cancelli» sopra il Gantt.
  await page.goto(`/e/${p.key}?scheda=piano`);
  const fasi = page.getByRole("region", { name: "Fasi e cancelli" });
  await expect(fasi).toBeVisible();
  const primoGantt = page.getByRole("button", { name: "Modifica la fase Analisi" }).nth(1);
  await expect(primoGantt).toBeVisible();
  const boxFasi = (await fasi.boundingBox())!;
  const boxGantt = (await primoGantt.boundingBox())!;
  expect(boxFasi.y).toBeLessThan(boxGantt.y);

  // P3: il pulsante solo sulla fase corrente; le altre dicono quando.
  await expect(fasi.getByRole("button", { name: "Chiedi l'approvazione del cancello" })).toHaveCount(1);
  await expect(
    fasi.getByRole("listitem", { name: "Analisi" }).getByRole("button", { name: "Chiedi l'approvazione del cancello" }),
  ).toBeVisible();
  await expect(fasi.getByRole("listitem", { name: "Disegno" })).toContainText(
    "Si chiede dopo l'approvazione di «Analisi»",
  );

  // P4: il cancello voluto dal modello si spegne solo con il perché.
  const analisi = fasi.getByRole("listitem", { name: "Analisi" });
  await analisi.getByRole("button", { name: "Modifica la fase Analisi" }).click();
  const menu = page.getByRole("dialog", { name: "Fase «Analisi»" });
  await expect(menu).toContainText("Per andare avanti si chiede l'approvazione del cancello dalla fase");
  await menu.getByRole("checkbox", { name: "Serve un'approvazione per passare alla fase successiva" }).uncheck();
  const motivo = menu.getByTestId("cancello-modello-motivo");
  await expect(motivo).toBeVisible();
  const spegni = motivo.getByRole("button", { name: "Spegni il cancello" });
  await expect(spegni).toBeDisabled();
  await motivo.getByLabel("Perché lo spegni").fill("Progetto interno: decide il PM");
  await spegni.click();
  await expect(analisi).toContainText("Si passa alla fase successiva senza approvazione.");
  await req.dispose();
});

test("fasi con il nome lungo: nel Gantt si leggono per intero; sul telefono una lista sola", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Nomi lunghi"),
    template: "waterfall",
  });
  await call(req, "POST", `/api/v1/projects/${p.key}/phases`, {
    name: "Analisi funzionale dei processi",
    gate_enabled: true,
  });
  await login(page, "admin");
  await page.goto(`/e/${p.key}?scheda=piano`);
  // L6: l'etichetta della fase non è tagliata (più righe, nome intero anche nel title).
  const etichetta = page.locator('[title="Analisi funzionale dei processi"]').first();
  await expect(etichetta).toBeVisible();
  const taglio = await etichetta.evaluate((el) => el.scrollHeight - el.clientHeight);
  expect(taglio).toBeLessThanOrEqual(1);
  await page.screenshot({ path: test.info().outputPath("piano-1440.png"), fullPage: true });

  // P2: a 375 px le fasi compaiono una volta sola.
  await page.setViewportSize({ width: 375, height: 900 });
  await page.goto(`/e/${p.key}?scheda=piano`);
  const fasi = page.getByRole("region", { name: "Fasi e cancelli" });
  await expect(fasi).toBeVisible();
  await expect(fasi.getByRole("listitem")).toHaveCount(7);
  await expect(page.getByRole("heading", { name: "Analisi funzionale dei processi" })).toHaveCount(0);
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("piano-375.png"), fullPage: true });
  await req.dispose();
});

test("cancello in approvazione: da quando, chi decide, e l'elenco dei progetti lo dice sotto il semaforo", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Cancello fermo"),
    template: "waterfall",
  });
  await call(req, "PUT", `/api/v1/elements/${p.key}/stakeholders/sponsor`, {
    reason: "prova",
    member_id: await memberId(req, "Marta Ferri"),
  });
  const piano = await call<{ phases: { id: string; name: string }[] }>(req, "GET", `/api/v1/projects/${p.key}/plan`);
  await call(req, "POST", `/api/v1/plan-phases/${piano.phases[0].id}/gate`);

  await login(page, "admin");
  await page.goto(`/e/${p.key}?scheda=piano`);
  const riga = page.getByRole("region", { name: "Fasi e cancelli" }).getByRole("listitem", { name: "Analisi" });
  await expect(riga).toContainText("In approvazione: decide Marta Ferri");
  await expect(riga.getByTestId("cancello-attesa")).toContainText("In attesa da oggi");
  await expect(page.getByTestId("fase-progetto")).toContainText("cancello in approvazione");

  await page.goto("/progetti");
  const elenco = page.getByRole("row").filter({ hasText: p.key });
  await expect(elenco.getByTestId("cancelli-in-attesa")).toContainText("1 cancello in attesa da oggi");
  await req.dispose();
});
