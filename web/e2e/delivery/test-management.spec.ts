// Gestione dei test (docs/development/test-management.md): piano dei test con cartelle, nuovo caso
// dalla pagina, passi scritti e salvati in una versione nuova, copertura sulla story, anche a
// 375 px. I dati di partenza li crea scripts/dev-demo-test.sh; le regole (versioni, conflitti,
// cartelle, permessi) le prova internal/itest/testmgmt_management_test.go.
import { test, expect } from "@playwright/test";
import { call, expectNoHorizontalScroll, login, uniq } from "../fixtures";
import { networkStalled } from "../fixtures";

test("piano dei test: cartelle e casi dei dati di esempio", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/test?space=WEB");
  await expect(page.getByRole("heading", { name: "Piano dei test" }).first()).toBeVisible();
  const tree = page.getByRole("complementary", { name: "Cartelle" });
  await tree.getByRole("button", { name: /^Accesso/ }).click();
  const cases = page.getByRole("region", { name: "Casi di test" });
  await expect(cases.getByText("Accesso con SPID all'area riservata")).toBeVisible();
  await expect(cases.getByText("Download del contratto firmato in PDF")).toHaveCount(0);
  // La cartella madre conta anche le sottocartelle.
  await tree.getByRole("button", { name: /^Area riservata/ }).click();
  await expect(cases.getByText("Download del contratto firmato in PDF")).toBeVisible();
});

test("nuovo caso, passi salvati in una versione nuova, copertura sulla story", async ({ page }) => {
  await login(page, "admin");
  const title = uniq("Bonifico verso IBAN estero");
  await page.goto("/test?space=WEB");
  await page.getByRole("button", { name: "Nuovo caso" }).click();
  const dlg = page.getByRole("dialog");
  await dlg.getByLabel("Titolo").fill(title);
  await dlg.getByRole("button", { name: "Crea e scrivi i passi" }).click();
  await expect(page).toHaveURL(/\/e\/TC-\d+/);
  const key = page.url().split("/e/")[1].split(/[?#]/)[0];
  const steps = page.getByRole("form", { name: "Passi" });
  await expect(steps).toBeVisible();
  await steps.getByLabel("Precondizioni").fill("Cliente con conto attivo");
  await steps.getByLabel("Azione").first().fill("Apri la pagina dei bonifici");
  await steps.getByLabel("Risultato atteso").first().fill("Compare il modulo");
  await steps.getByRole("button", { name: "Aggiungi un passo" }).click();
  await steps.getByLabel("Azione").nth(1).fill("Inserisci un IBAN tedesco");
  await steps.getByLabel("Risultato atteso").nth(1).fill("Il bonifico è accettato");
  await steps.getByRole("button", { name: "Salva i passi" }).click();
  await expect
    .poll(async () => (await call(page.request, "GET", `/api/v1/testing/cases/${key}`)).steps_version, {
      timeout: 15000,
    })
    .toBe(2);
  const c = await call(page.request, "GET", `/api/v1/testing/cases/${key}`);
  expect(c.step_list).toHaveLength(2);
  expect(c.preconditions).toBe("Cliente con conto attivo");

  // Collegato a una story, il caso compare nella sua scheda «Test».
  const story = await call(page.request, "POST", "/api/v1/work/spaces/WEB/items", {
    type: "story",
    title: uniq("Bonifici esteri"),
  });
  await call(page.request, "POST", `/api/v1/testing/cases/${key}/verifies`, { target: story.key });
  await page.goto(`/e/${story.key}`);
  await page
    .getByRole("tab", { name: "Test" })
    .or(page.getByRole("button", { name: "Test", exact: true }))
    .first()
    .click();
  await expect(page.getByRole("region", { name: "Test" }).getByText(title)).toBeVisible();
});

test("a 375 px: piano dei test e pagina del caso senza scorrimento orizzontale", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 800 });
  await login(page, "admin");
  await page.goto("/test?space=WEB");
  await expect(page.getByRole("region", { name: "Casi di test" })).toBeVisible();
  await networkStalled(page);
  await expectNoHorizontalScroll(page);
  const plan = await call(page.request, "GET", "/api/v1/testing/plan?space=WEB");
  await page.goto(`/e/${plan.items[0].key}`);
  await expect(
    page
      .getByRole("region", { name: "Passi" })
      .or(page.getByRole("form", { name: "Passi" }))
      .first(),
  ).toBeVisible();
  await expectNoHorizontalScroll(page);
});

test("ciclo: casi pianificati, esecuzione passo per passo, bug dal passo fallito", async ({ page }) => {
  await login(page, "admin");
  // Un ciclo nuovo con un caso di due passi, per non dipendere dagli altri test.
  const c = await call(page.request, "POST", "/api/v1/testing/cases", {
    space: "WEB",
    title: uniq("Ricerca contratti"),
    steps: [
      { action: "Apri «I miei contratti»", expected: "Compare l'elenco" },
      { action: "Cerca per numero", expected: "Compare il contratto", data: "C-2026-001" },
    ],
  });
  const cy = await call(page.request, "POST", "/api/v1/testing/cycles", {
    name: uniq("Ciclo e2e"),
    application: "WEB-AR",
    version: "3.2.1",
    environment: "collaudo",
  });
  await call(page.request, "POST", `/api/v1/testing/cycles/${cy.id}/items`, { cases: [c.key] });

  await page.goto("/test/cycles");
  await page.getByRole("link", { name: cy.name }).click();
  await expect(page.getByRole("heading", { name: cy.name })).toBeVisible();
  const items = page.getByRole("region", { name: "Casi pianificati" });
  await items.getByRole("button", { name: "Esegui" }).click();
  await expect(page).toHaveURL(/\/test\/runs\//);

  // Passo 1 superato, passo 2 fallito con il risultato effettivo e il bug.
  const step1 = page.getByRole("listitem", { name: "Passo 1" });
  await step1.getByRole("button", { name: "Superato" }).click();
  await expect(step1.getByRole("button", { name: "Superato" })).toHaveAttribute("aria-pressed", "true");
  const step2 = page.getByRole("listitem", { name: "Passo 2" });
  await step2.getByRole("button", { name: "Fallito" }).click();
  await step2.getByLabel("Risultato effettivo").fill("Nessun risultato");
  await step2.getByLabel("Risultato effettivo").blur();
  await step2.getByRole("button", { name: "Crea il bug da questo passo" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Crea il bug" }).click();
  await expect(step2.getByText(/^Bug:/)).toBeVisible();
  await page.getByRole("button", { name: "Concludi" }).click();
  await expect(page.getByRole("region", { name: "Esecuzione conclusa" })).toBeVisible();

  const v = await call(page.request, "GET", `/api/v1/testing/cycles/${cy.id}`);
  expect(v.counts.failed).toBe(1);
  expect(v.defects).toHaveLength(1);
  const bug = await call(page.request, "GET", `/api/v1/elements/${v.defects[0].element_key}`);
  expect(bug.element.body_text).toContain("Risultato effettivo: Nessun risultato");
  expect(bug.element.body_text).toContain("Dati: C-2026-001");
});

test("a 375 px: cicli ed esecuzione senza scorrimento orizzontale, pulsanti da 44 px", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 800 });
  await login(page, "admin");
  await page.goto("/test/cycles");
  await expect(page.getByRole("region", { name: "Elenco dei cicli" })).toBeVisible();
  await networkStalled(page);
  await expectNoHorizontalScroll(page);
  const cycles = await call(page.request, "GET", "/api/v1/testing/cycles?status=open");
  const demo = cycles.items.find((c: { name: string }) => c.name === "Regressione area riservata 3.2");
  const cy = await call(page.request, "GET", `/api/v1/testing/cycles/${demo.id}`);
  await page.setViewportSize({ width: 790, height: 900 });
  await page.goto(`/test/cycles/${demo.id}`);
  const value = page.getByRole("region", { name: "Dati del ciclo" }).locator("dd").first();
  await expect(value).toBeVisible();
  expect((await value.boundingBox())!.width).toBeGreaterThan(150);
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 375, height: 800 });
  const it = cy.items.find((x: { steps: number; open_run_id: string | null }) => x.steps > 0);
  const run = await call(page.request, "POST", `/api/v1/testing/items/${it.id}/runs`);
  await page.goto(`/test/runs/${run.id}`);
  const ok = page.getByRole("listitem", { name: "Passo 1" }).getByRole("button", { name: "Superato" });
  await expect(ok).toBeVisible();
  expect((await ok.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await expectNoHorizontalScroll(page);
  await call(page.request, "DELETE", `/api/v1/testing/runs/${run.id}`);
});

test("configurazione: strumento dei test e risultati JUnit dalla pipeline", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/settings/test");
  await expect(page.getByRole("heading", { name: "Gestione dei test", level: 1 })).toBeVisible();
  const tool = page.getByRole("region", { name: "Strumento dei test" });
  await expect(tool.getByRole("radio", { name: /^Entrambi/ })).toBeChecked();
  // Il file JUnit della pipeline crea i casi automatici e il ciclo.
  const r = await page.request.post("/api/v1/testing/junit?application=WEB-AR&version=3.3.0&environment=ci", {
    headers: { "Content-Type": "application/xml" },
    data: `<testsuite name="LoginTest"><testcase classname="it.esempio.LoginTest" name="${uniq("accesso")}"/></testsuite>`,
  });
  expect(r.status()).toBe(202);
  const rep = await r.json();
  expect(rep.passed).toBe(1);
  await page.goto(`/test/cycles/${rep.cycle.id}`);
  await expect(page.getByRole("heading", { name: "Automatici · 3.3.0 · ci" })).toBeVisible();
});
