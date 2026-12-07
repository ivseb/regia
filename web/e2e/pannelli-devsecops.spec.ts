// I cinque pannelli DevSecOps sugli scenari dell'organizzazione «esempio» (internal/modules/devsecops/scenari):
// che cosa chiede una decisione, i rami con la loro pull request, i rilasci con la change provvisoria, gli
// ambienti che divergono, le vulnerabilità per intervento, il percorso di un'applicazione e i collegamenti.
import { test, expect, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import { expectNoHorizontalScroll, login, reteFerma } from "./fixtures";

const axePath = createRequire(import.meta.url).resolve("axe-core/axe.min.js");
test.use({ bypassCSP: true });

/** Violazioni gravi (serious, critical) delle regole WCAG 2.1 A e AA dentro un elemento. */
async function axeSerious(page: Page, selector: string): Promise<{ id: string; targets: string[][] }[]> {
  await page.addScriptTag({ path: axePath });
  return page.evaluate(async (sel) => {
    // @ts-expect-error axe è globale dopo addScriptTag
    const r = await window.axe.run(sel, { runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] }, resultTypes: ["violations"] });
    return r.violations
      .filter((v: { impact: string }) => v.impact === "serious" || v.impact === "critical")
      .map((v: { id: string; nodes: { target: string[] }[] }) => ({ id: v.id, targets: v.nodes.slice(0, 5).map((n) => n.target) }));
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

  await page.goto("/devsecops/sviluppo");
  await page.getByTestId("tabella-rami").getByRole("link", { name: "web-spedizioni" }).first().click();
  await expect(page.getByTestId("percorso-applicazione")).toBeVisible();
  await expect(page.getByTestId("percorso-applicazione")).toContainText("produzione");
});

test("Sviluppo: i rami con la pull request, il robot, le differenze di vulnerabilità e i filtri", async ({ page }) => {
  await login(page, "admin", "esempio");
  await page.goto("/devsecops/sviluppo");
  const robot = page.getByTestId("ramo-renovate/vite-8");
  await expect(robot).toContainText("#");
  await expect(robot).toContainText("aperta da un robot");
  // Chi non ha lavoro in corso sta dietro un pulsante.
  const prima = await page.locator('[data-testid^="ramo-"]').count();
  await page.getByTestId("mostra-fermi").click();
  expect(await page.locator('[data-testid^="ramo-"]').count()).toBeGreaterThan(prima);
  await page.goto("/devsecops/sviluppo?chi=persone");
  await expect(page.locator('[data-testid^="ramo-"]').first()).toBeVisible();
  await expect(robot).toHaveCount(0);
  await page.getByTestId("sviluppo-vista").getByRole("button", { name: "Aggiornamenti e immagini" }).click();
  await expect(page.getByTestId("tabella-aggiornamenti")).toContainText("Renovate");
  await expect(page.getByTestId("tabella-immagini").getByRole("row")).not.toHaveCount(0);
});

test("Rilasci: che cosa manca, la change provvisoria, le certificazioni fatte", async ({ page }) => {
  await login(page, "admin", "esempio");
  await page.goto("/rilasci");
  const provvisorio = page.getByTestId("rilascio").filter({ hasText: "provvisori" }).first();
  await expect(provvisorio).toBeVisible();
  if ((await provvisorio.getAttribute("open")) === null) await provvisorio.locator("summary").first().click();
  await expect(provvisorio.getByRole("heading", { name: "Che cosa manca" })).toBeVisible();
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
  await page.goto("/devsecops/ambienti");
  await expect(page.getByTestId("matrice-ambienti")).toBeVisible();
  const righe = page.locator('[data-testid^="riga-"]');
  const prima = await righe.count();
  await page.getByTestId("mostra-quiete").click();
  expect(await righe.count()).toBeGreaterThan(prima);
  await page.getByTestId("ambienti-tipo").getByRole("button", { name: "Tutti" }).click();
  await expect(page.getByTestId("ambienti-temporanei")).toBeVisible();

  await page.goto("/devsecops/vulnerabilita");
  await expect(page.getByTestId("interventi-todo").getByTestId("intervento").first()).toBeVisible();
  // Già corretta: si dice dove gira la versione nuova, non la vecchia.
  await expect(page.getByTestId("interventi-ready").getByRole("row").filter({ hasText: "2026.11.2" })).toContainText("Gira già in collaudo");
  const n = await page.getByTestId("intervento").count();
  await page.getByLabel("Anche medie e basse").check();
  await expect.poll(() => page.getByTestId("intervento").count()).toBeGreaterThan(n);
});

test("un'azione chiesta da un pannello parte e si ritrova tra le azioni chieste", async ({ page }) => {
  await login(page, "admin", "esempio");
  await page.goto("/devsecops/sviluppo");
  await page.getByTestId("ramo-renovate/vite-8").getByTestId("azione-merge_update").click();
  const dialogo = page.getByRole("dialog");
  await dialogo.getByTestId("azione-conferma").click();
  await expect(page.getByText(/OP-\d+/).first()).toBeVisible();
  await page.goto("/devsecops/vulnerabilita?vista=operazioni");
  await expect(page.getByText(/OP-\d+/).first()).toBeVisible();
});

const PAGINE = ["/devsecops", "/devsecops/sviluppo", "/devsecops/sviluppo?vista=aggiornamenti", "/rilasci", "/devsecops/ambienti?tipo=tutti", "/devsecops/vulnerabilita", "/configurazione/collegamenti"];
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
      await reteFerma(page);
      await expectNoHorizontalScroll(page);
      expect(await axeSerious(page, "main"), path).toEqual([]);
    }
    expect(errori).toEqual([]);
  });
}

test("gli indirizzi di prima portano alle pagine nuove", async ({ page }) => {
  await login(page, "admin", "esempio");
  for (const [prima, dopo] of [
    ["/devsecops/applicazioni", /\/devsecops\/ambienti$/],
    ["/devsecops/installazioni", /\/devsecops\/ambienti\?vista=installazioni/],
    ["/devsecops/aderenza", /\/configurazione\/devsecops\/politica\?tab=aderenza/],
    ["/devsecops/vulnerabilita?vista=ambienti", /\/devsecops\/ambienti$/],
    ["/devsecops/vulnerabilita?vista=aggiornamenti", /\/devsecops\/sviluppo\?vista=aggiornamenti/],
  ] as const) {
    await page.goto(prima);
    await expect(page).toHaveURL(dopo);
  }
});
