// I pannelli DevSecOps sugli scenari dell'organizzazione «esempio» (internal/modules/devsecops/scenarios):
// che cosa chiede una decisione, il cruscotto coi grafici, i rami con la loro pull request, i rilasci con la change provvisoria, gli
// ambienti che divergono, le vulnerabilità per intervento, il percorso di un'applicazione e i collegamenti.
import { test, expect, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import { expectNoHorizontalScroll, login, networkStalled } from "../fixtures";

const axePath = createRequire(import.meta.url).resolve("axe-core/axe.min.js");
test.use({ bypassCSP: true });

/** Violazioni gravi (serious, critical) delle regole WCAG 2.1 A e AA dentro un elemento. */
async function axeSerious(page: Page, selector: string): Promise<{ id: string; targets: string[][] }[]> {
  await page.addScriptTag({ path: axePath });
  return page.evaluate(async (sel) => {
    // @ts-expect-error axe è globale dopo addScriptTag
    const r = await window.axe.run(sel, {
      runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] },
      resultTypes: ["violations"],
    });
    return r.violations
      .filter((v: { impact: string }) => v.impact === "serious" || v.impact === "critical")
      .map((v: { id: string; nodes: { target: string[] }[] }) => ({
        id: v.id,
        targets: v.nodes.slice(0, 5).map((n) => n.target),
      }));
  }, selector);
}

test("da «Da decidere» al pannello giusto, e il percorso dell'applicazione", async ({ page }) => {
  await login(page, "admin", "esempio");
  await page.goto("/devsecops");
  await expect(page.getByTestId("decidere-riepilogo")).toContainText(/\d+ cose da decidere/);
  // Una riga dice di chi si tratta, che cosa succede e che cosa si può fare.
  const attesa = page.locator('[data-testid="decisione"][data-codice="waiting"]').first();
  await expect(attesa).toContainText("produzione");
  await expect(page.locator('[data-testid="decisione"][data-codice="secret"]').first()).toBeVisible();
  await page.getByTestId("decidere-gruppi").getByRole("button", { name: "Per responsabile" }).click();
  await expect(page.getByRole("heading", { name: "Team Canali" })).toBeVisible();
  await expect(page.getByTestId("decisione").first()).toBeVisible();

  await page.goto("/devsecops/development");
  await page.getByTestId("tabella-rami").getByRole("link", { name: "web-spedizioni" }).first().click();
  await expect(page.getByTestId("percorso-applicazione")).toBeVisible();
  // In cima che cosa gira, con la sicurezza di oggi; poi ogni ramo con dove gira.
  await expect(page.getByTestId("stato-api-spedizioni-produzione")).toContainText("uscite dopo il rilascio");
  await expect(page.getByTestId("stato-api-spedizioni-preproduzione")).toContainText("questa ne chiude");
  await expect(page.getByTestId("ramo-feature/ritiro-serale")).toContainText("ambiente temporaneo");
  await expect(page.getByTestId("ramo-hotfix/arrotondamento")).toContainText("1.7.2");
  await page.getByTestId("tappe").locator("summary").first().click();
  await expect(page.getByTestId("percorso-web-spedizioni")).toBeVisible();
});

test("Cruscotto: i numeri, i grafici e i filtri con un clic, che restano nell'indirizzo", async ({ page }) => {
  await login(page, "admin", "esempio");
  await page.goto("/devsecops/dashboard");
  const righe = page.locator('[data-testid^="stato-"]');
  await expect(page.getByTestId("andamento-critical")).toBeVisible();
  await expect(page.getByTestId("numero-critical")).toContainText("in più di una settimana fa");
  const tutte = await righe.count();
  // Un numero filtra la tabella.
  await page.getByTestId("numero-critical").click();
  await expect(page).toHaveURL(/only=critical/);
  await expect.poll(() => righe.count()).toBeLessThan(tutte);
  await page.getByTestId("togli-filtri").click();
  await expect.poll(() => righe.count()).toBe(tutte);
  // Una casella filtra tutta la pagina.
  await page.getByTestId("griglia-per").getByRole("button", { name: "Per asset" }).click();
  await page.getByTestId("casella-Spedire un pacco-preproduzione").click();
  await expect(page).toHaveURL(/env=preproduzione/);
  await expect(page.getByTestId("stato-web-spedizioni-preproduzione")).toBeVisible();
  await expect(page.getByTestId("stato-magazzino-core-produzione")).toHaveCount(0);
  await page.reload();
  await expect(page.getByTestId("stato-web-spedizioni-preproduzione")).toBeVisible();
  // I rilasci si raggruppano per change, anche con più servizi.
  await page.goto("/devsecops/dashboard?days=90");
  await expect(page.getByTestId("rilasci").getByTestId("uscita").filter({ hasText: "CHG-2164" })).toContainText(
    "api-spedizioni",
  );
});

test("la scheda di un asset apre il cruscotto già filtrato", async ({ page }) => {
  await login(page, "admin", "esempio");
  await page.goto("/devsecops/dashboard?by=asset");
  await expect(page.getByTestId("griglia")).toContainText("Consegnare un pacco");
  await page.goto("/e/AST-1?tab=production");
  await page.getByTestId("vai-cruscotto").click();
  await expect(page).toHaveURL(/dashboard\?asset=AST-1/);
  await expect(page.getByTestId("togli-filtri")).toBeVisible();
});

test("Sviluppo: i rami con la pull request, il robot, le differenze di vulnerabilità e i filtri", async ({ page }) => {
  await login(page, "admin", "esempio");
  await page.goto("/devsecops/development");
  const robot = page.getByTestId("ramo-renovate/vite-8");
  await expect(robot).toContainText("#");
  await expect(robot).toContainText("aperta da un robot");
  // Chi non ha lavoro in corso sta dietro un pulsante.
  const prima = await page.locator('[data-testid^="ramo-"]').count();
  await page.getByTestId("mostra-fermi").click();
  expect(await page.locator('[data-testid^="ramo-"]').count()).toBeGreaterThan(prima);
  await page.goto("/devsecops/development?who=people");
  await expect(page.locator('[data-testid^="ramo-"]').first()).toBeVisible();
  await expect(robot).toHaveCount(0);
  await page.getByTestId("sviluppo-vista").getByRole("button", { name: "Aggiornamenti e immagini" }).click();
  await expect(page.getByTestId("tabella-aggiornamenti")).toContainText("Renovate");
  await expect(page.getByTestId("tabella-immagini").getByRole("row")).not.toHaveCount(0);
});

test("Rilasci: che cosa manca, la change provvisoria, le certificazioni fatte", async ({ page }) => {
  await login(page, "admin", "esempio");
  await page.goto("/releases");
  const provisional = page.getByTestId("rilascio").filter({ hasText: "provvisori" }).first();
  await expect(provisional).toBeVisible();
  if ((await provisional.getAttribute("open")) === null) await provisional.locator("summary").first().click();
  await expect(provisional.getByRole("heading", { name: "Che cosa manca" })).toBeVisible();
  await expect(page.getByTestId("certificazioni").getByRole("link", { name: "Vedi le prove" }).first()).toBeVisible();
  // Il numero di versione non si presenta mai come una change.
  await expect(page.getByTestId("pannello-rilasci")).not.toContainText(/APP-\w+@/);
  await page.getByTestId("tutti-i-rilasci").click();
  await expect(page.getByTestId("elenco-rilasci")).toBeVisible();
  await page.getByTestId("torna-pannello-rilasci").click();
  await expect(page.getByTestId("pannello-rilasci")).toBeVisible();
});

test("Ambienti e Vulnerabilità: prima chi ha qualcosa, il resto a richiesta", async ({ page }) => {
  await login(page, "admin", "esempio");
  await page.goto("/devsecops/environments");
  await expect(page.getByTestId("matrice-ambienti")).toBeVisible();
  const righe = page.locator('[data-testid^="riga-"]');
  const prima = await righe.count();
  await page.getByTestId("mostra-quiete").click();
  expect(await righe.count()).toBeGreaterThan(prima);
  await page.getByTestId("ambienti-tipo").getByRole("button", { name: "Tutti" }).click();
  await expect(page.getByTestId("ambienti-temporanei")).toBeVisible();

  await page.goto("/devsecops/vulnerabilities");
  await expect(page.getByTestId("interventi-todo").getByTestId("intervento").first()).toBeVisible();
  // Già corretta: si dice dove gira la versione nuova, non la vecchia.
  await expect(page.getByTestId("interventi-ready").getByRole("row").filter({ hasText: "2026.11.2" })).toContainText(
    "Gira già in collaudo",
  );
  const n = await page.getByTestId("intervento").count();
  await page.getByLabel("Anche medie e basse").check();
  await expect.poll(() => page.getByTestId("intervento").count()).toBeGreaterThan(n);
});

test("un'azione chiesta da un pannello parte e si ritrova tra le azioni chieste", async ({ page }) => {
  await login(page, "admin", "esempio");
  await page.goto("/devsecops/development");
  await page.getByTestId("ramo-renovate/vite-8").getByTestId("azione-merge_update").click();
  const dialogo = page.getByRole("dialog");
  await dialogo.getByTestId("azione-conferma").click();
  await expect(page.getByText(/OP-\d+/).first()).toBeVisible();
  await page.goto("/devsecops/vulnerabilities?view=operations");
  await expect(page.getByText(/OP-\d+/).first()).toBeVisible();
});

const PAGINE = [
  "/devsecops/map",
  "/devsecops/map?group=asset&lens=importance",
  "/devsecops/applications",
  "/devsecops/applications?group=fix",
  "/devsecops",
  "/devsecops/pipeline",
  "/devsecops/dashboard",
  "/devsecops/dashboard?by=asset&env=tutti&days=90",
  "/devsecops/applications/ARC-1",
  "/devsecops/development",
  "/devsecops/development?view=updates",
  "/releases",
  "/devsecops/environments?kind=all",
  "/devsecops/vulnerabilities",
  "/settings/links",
];
for (const width of [1440, 375]) {
  test(`i pannelli a ${width} px: niente scorrimento di lato, niente errori di accessibilità`, async ({ page }) => {
    test.setTimeout(120_000);
    const errori: string[] = [];
    page.on("pageerror", (e) => errori.push(e.message));
    await page.setViewportSize({ width, height: 900 });
    await login(page, "admin", "esempio");
    for (const path of PAGINE) {
      await page.goto(path);
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      await networkStalled(page);
      await expectNoHorizontalScroll(page);
      expect(await axeSerious(page, "main"), path).toEqual([]);
    }
    expect(errori).toEqual([]);
  });
}

test("gli indirizzi di prima portano alle pagine nuove", async ({ page }) => {
  await login(page, "admin", "esempio");
  for (const [prima, dopo] of [
    ["/devsecops/installations", /\/devsecops\/environments\?view=installations/],
    ["/devsecops/adherence", /\/settings\/devsecops\/policy\?tab=adherence/],
    ["/devsecops/vulnerabilities?view=environments", /\/devsecops\/environments$/],
    ["/devsecops/vulnerabilities?view=updates", /\/devsecops\/development\?view=updates/],
  ] as const) {
    await page.goto(prima);
    await expect(page).toHaveURL(dopo);
  }
});

test("presidio operativo, ricerca e cronologia del servizio", async ({ page }) => {
  await login(page, "admin", "esempio");
  await page.goto("/devsecops");
  await page
    .getByTestId("presidio")
    .getByRole("link", { name: /ramo principale rotto/i })
    .click();
  await expect(page).toHaveURL(/\/devsecops\/pipeline\?wait=broken/);
  await expect(page.getByTestId("pannello-pipeline")).toBeVisible();
  // La cronologia dei controlli sta nella scheda di ogni applicazione.
  await page.goto("/devsecops/development");
  await page.getByTestId("tabella-rami").getByRole("link", { name: "web-spedizioni" }).first().click();
  await page.getByRole("button", { name: "Vedi le pipeline di questa applicazione" }).click();
  const panel = page.getByTestId("pipeline-list");
  await expect(panel.getByTestId("pipeline-service").first()).toBeVisible();
  await panel.getByRole("searchbox").fill("zzzero-servizi-corrispondenti");
  await expect(panel).toContainText("Nessun risultato");
  await panel.getByRole("searchbox").clear();
  await panel.getByRole("button", { name: "Cronologia e controlli" }).first().click();
  await expect(panel.getByTestId("pipeline-history")).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.goto("/devsecops/vulnerabilities");
  await page
    .getByTestId("exposure")
    .getByRole("button", { name: /Tutte le esposizioni/ })
    .click();
  await expect(page.getByTestId("exposure-list")).toBeVisible();
  await page.goto("/devsecops/vulnerabilities/prepare");
  const goal = page.getByTestId("adoption-goal");
  await goal.getByRole("button", { name: "Ricevere scansioni" }).click();
  await expect(goal).toContainText("senza accesso al repository");
  await page.goto("/devsecops/metrics");
  await expect(page.getByTestId("delivery-summary")).toContainText("rework_for");
});
