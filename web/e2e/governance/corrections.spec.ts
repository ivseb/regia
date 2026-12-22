// Correzioni giudicate (internal/modules/devsecops/metrics/fixes.go e remedy/fixview.go, pages/vulnerabilities/Fixes.tsx):
// il correttore del CI manda il resoconto di un override su un'applicazione a criticità alta; la
// politica predefinita lo giudica rosso. Dalla vista «Correzioni» l'amministratore lo vede con i
// motivi, la linea del tempo e i dettagli tecnici chiusi, lo firma e lo ritrova firmato; la
// vulnerabilità che corregge mostra la correzione nel suo dettaglio.
import { test, expect, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import { apiAs, call, login, uniq } from "../fixtures";
import { networkStalled } from "../fixtures";

// axe-core (come triage.spec.ts): la CSP dell'app blocca lo script iniettato, quindi qui la si ignora.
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

test("correzioni: un override rosso con i motivi, la firma e la correzione nel dettaglio della vulnerabilità", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  const tag = Date.now().toString(36).toUpperCase().slice(-5) + Math.floor(Math.random() * 100);
  const digits = tag.replace(/\D/g, "").padEnd(5, "3").slice(0, 5);
  const cve = `CVE-2026-6${digits}`;
  const code = `FX${tag}`;
  const name = uniq("Ordini web");
  const svc = `ordini-${tag.toLowerCase()}`;

  // --- Dati: un'applicazione a criticità alta con un servizio in produzione e una CVE alta su express.
  const { req } = await apiAs(playwright, baseURL!, "admin");
  await call(req, "POST", "/api/v1/architecture/applications/import", {
    csv: `codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n${code};${name};alta;no;personali;Team ${code};\n`,
  });
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${code}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const service = { name: svc, repository: `shop/${svc}`, application: code };
  const at = new Date(Date.now() - 2 * 86_400_000).toISOString();
  await call(ci, "POST", "/api/v1/devsecops/releases", {
    format: "regia.devsecops/v1",
    service,
    version: "1.0.0",
    environment: "prod",
    at,
  });
  await call(ci, "POST", "/api/v1/devsecops/vuln-reports", {
    format: "regia.devsecops/v1",
    service,
    version: "1.0.0",
    scanner: "grype",
    scanned_at: at,
    vulnerabilities: [{ id: cve, severity: "high", package: "express", version: "4.19.2", layer: "app" }],
  });
  await expect
    .poll(
      async () => (await call<{ total: number }>(req, "GET", `/api/v1/devsecops/vuln/items?q=${cve}&stage=all`)).total,
      { timeout: 20_000 },
    )
    .toBe(1);

  // --- Il correttore: override di express tramite body-parser, prove invariate. Criticità alta: rosso.
  await call(ci, "POST", "/api/v1/devsecops/fix-attempts", {
    format: "regia.devsecops/v1",
    service,
    ref: "fix/express",
    base_version: "1.0.0",
    version: "1.0.2",
    status: "ready",
    engine: "correttore",
    changes: [{ package: "express", from: "4.19.2", to: "4.21.0", strategy: "override", parent: "body-parser" }],
    checks: [{ name: "test", before: "passed", after: "passed" }],
    tests: { before: 120, after: 120 },
    fixed: [cve],
  });
  await ci.dispose();
  const fixes = () =>
    call<{ items: { code: string; verdict: string }[] }>(
      req,
      "GET",
      `/api/v1/devsecops/vuln/fixes?status=all&service=${svc}`,
    );
  await expect.poll(async () => (await fixes()).items.length, { timeout: 20_000 }).toBe(1);
  const fx = (await fixes()).items[0];
  expect(fx.verdict).toBe("red");
  await req.dispose();

  // --- L'amministratore apre la vista «Correzioni» filtrata sul servizio.
  await login(page, "admin");
  await page.goto(`/devsecops/vulnerabilities?q=${svc}`);
  await page.getByTestId("vulnerabilita-viste").getByRole("button", { name: "Correzioni in corso" }).click();
  await expect(page).toHaveURL(/view=fixes/);
  await page.getByRole("group", { name: "Stato delle correzioni" }).getByRole("button", { name: "Da firmare" }).click();
  const riga = page.getByTestId("riga-correzione").filter({ hasText: fx.code });
  await expect(riga).toHaveCount(1);
  await expect(riga).toContainText("rosso");
  await expect(riga).toContainText("Forzatura di una dipendenza indiretta");
  await expect(riga).toContainText(name);
  await expect(riga).toContainText("1.0.0 → 1.0.2");
  await expect(riga).toContainText(/da firmare da .+ \(0 di 1\)/);

  // --- Il dettaglio: l'indirizzo ricorda la correzione; motivi, linea del tempo, vulnerabilità corretta.
  await riga.getByRole("button", { name: new RegExp(fx.code) }).click();
  await expect(page).toHaveURL(new RegExp(`fx=${fx.code}`));
  const det = riga.getByTestId("dettaglio-correzione");
  const verdetto = det.getByRole("region", { name: "Verdetto" });
  await expect(verdetto.locator('[data-livello="red"]')).toContainText(
    "un override che forza una dipendenza indiretta, su un'applicazione a criticità alta",
  );
  await expect(verdetto.locator('[data-livello="green"]')).toContainText(
    "Ricontrollo in attesa della scansione di 1.0.2",
  );
  const tempo = det.getByRole("region", { name: "Linea del tempo" });
  await expect(tempo).toContainText("verdetto rosso");
  await expect(tempo).toContainText(/Aspetta la firma di chi fa sicurezza.* \(0 di 1\)/);
  await expect(det.getByRole("region", { name: "Vulnerabilità che corregge" })).toContainText(cve);
  // I dettagli tecnici sono chiusi: la libreria e la strada si vedono solo aprendoli.
  const technical = det.getByTestId("dettagli-tecnici");
  await expect(technical.getByText("tramite body-parser")).toBeHidden();
  await technical.getByText("Dettagli tecnici").click();
  await expect(technical.getByText("tramite body-parser")).toBeVisible();
  await expect(technical).toContainText("forzata (override)");
  await expect(technical).toContainText("120 prima, 120 dopo");

  await networkStalled(page);
  expect(
    await axeSerious(page, '[data-testid="dettaglio-correzione"]'),
    "accessibilità del dettaglio della correzione",
  ).toEqual([]);

  // --- Respingere chiede una nota; firmare no.
  await det.getByRole("button", { name: "Respingi", exact: true }).click();
  const reject = page.getByRole("dialog", { name: `Respingi ${fx.code}` });
  await expect(reject.getByRole("button", { name: "Respingi", exact: true })).toBeDisabled();
  await reject.getByRole("button", { name: "Annulla" }).click();
  await det.getByRole("button", { name: "Firma", exact: true }).click();
  const firma = page.getByRole("dialog", { name: `Firma ${fx.code}` });
  await firma
    .getByLabel("Nota (facoltativa)")
    .fill("Override temporaneo: body-parser si aggiorna nel prossimo rilascio.");
  await firma.getByRole("button", { name: "Firma", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: `${fx.code} firmata.` })).toBeVisible();

  // Firmata: non è più tra quelle da firmare; con «Tutte» la riga dice «firmata» e la firma ha la nota.
  await expect(page.getByTestId("riga-correzione").filter({ hasText: fx.code })).toHaveCount(0);
  await page.getByRole("group", { name: "Stato delle correzioni" }).getByRole("button", { name: "Tutte" }).click();
  await expect(riga).toContainText("firmata");
  const firmata = riga.getByTestId("dettaglio-correzione");
  await expect(firmata.getByTestId("firma")).toContainText("Firmata");
  await expect(firmata.getByTestId("firma")).toContainText("Override temporaneo");
  await expect(firmata.getByRole("region", { name: "Linea del tempo" })).toContainText("Firmata da");
  await expect(firmata.getByRole("button", { name: "Firma", exact: true })).toHaveCount(0);
  await expect(firmata.getByRole("button", { name: "Ritira" })).toBeVisible();

  // --- Il dettaglio della vulnerabilità mostra la correzione e porta alla vista delle correzioni.
  await page.goto(`/devsecops/vulnerabilities?q=${cve}`);
  const voce = page.locator("li").filter({ has: page.getByRole("button", { name: new RegExp(cve) }) });
  await voce.getByRole("button", { name: new RegExp(cve) }).click();
  const corr = voce.getByTestId("correzioni-vulnerabilita");
  await expect(corr).toContainText(fx.code);
  await expect(corr).toContainText("rosso");
  await expect(corr).toContainText("firmata");
  await expect(voce).toContainText("correzione firmata o respinta");
  await corr.getByRole("link", { name: fx.code }).click();
  await expect(page).toHaveURL(new RegExp(`view=fixes.*fx=${fx.code}|fx=${fx.code}.*view=fixes`));
  await expect(page.getByTestId("dettaglio-correzione")).toBeVisible();

  // --- La pagina della CVE: il titolo è il suo codice, dice come si chiude, porta la linea del tempo della
  // correzione e un collegamento alla correzione dalla riga dell'applicazione.
  await page.goto(`/devsecops/vulnerabilities?view=cve&cve=${cve}`);
  await expect(page.getByRole("heading", { level: 1 })).toContainText(cve);
  const come = page.getByTestId("come-si-chiude");
  await expect(come).toContainText("Si chiude da sola quando la produzione non ha più la versione");
  await expect(come).toContainText(fx.code);
  await expect(come.getByRole("region", { name: "Linea del tempo" })).toContainText("Firmata da");
  const colpita = page.getByTestId("dettaglio-cve").getByRole("row").filter({ hasText: name });
  await colpita.getByTestId("vai-correzione").click();
  await expect(page).toHaveURL(new RegExp(`fx=${fx.code}`));
  await expect(page.getByTestId("dettaglio-correzione")).toBeVisible();
  await page.screenshot({ path: "test-results/vuln-cve-come-si-chiude.png", fullPage: true });
});
