// «Prepara le vulnerabilità» (internal/modules/devsecops/remedy/prepare.go, pages/vulnerabilities/Prepare.tsx):
// dalla pagina Vulnerabilità si apre la lista di controllo; un'applicazione con un rilascio che ha
// SBOM e scansione mostra quel passo fatto e la scansione settimanale fra ciò che si può fare; il pulsante del
// passo porta alla pagina dei token; quante applicazioni mandano tutto è lo stesso numero di «Collegamenti»; la pagina non ha violazioni gravi di accessibilità.
import { test, expect, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import { apiAs, call, login, uniq } from "../fixtures";
import { networkStalled, scegli } from "../fixtures";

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

test("prepara le vulnerabilità: si apre dalla pagina Vulnerabilità, mostra i passi, il pulsante porta alla pagina giusta", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  const tag = Date.now().toString(36).toUpperCase().slice(-5) + Math.floor(Math.random() * 100);
  const code = `PV${tag}`;
  const name = uniq("Inventario");
  const svc = `inventario-${tag.toLowerCase()}`;

  // --- Dati: un'applicazione con un servizio rilasciato tre giorni fa, con SBOM e scansione.
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const imp = await call<{ created: number }>(req, "POST", "/api/v1/architecture/applications/import", {
    csv: `codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n${code};${name};media;no;nessuno;Team ${code};\n`,
  });
  expect(imp.created, "applicazione importata").toBe(1);
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${code}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const service = { name: svc, repository: `shop/${svc}`, application: code };
  const at = new Date(Date.now() - 3 * 86_400_000).toISOString();
  await call(ci, "POST", "/api/v1/devsecops/releases", {
    format: "regia.devsecops/v1",
    service,
    version: "1.0.0",
    environment: "prod",
    at,
  });
  await call(ci, "POST", "/api/v1/devsecops/sboms", {
    format: "regia.devsecops/v1",
    service,
    version: "1.0.0",
    document: {
      bomFormat: "CycloneDX",
      specVersion: "1.5",
      components: [{ type: "library", name: "lodash", version: "4.17.20", purl: "pkg:npm/lodash@4.17.20" }],
    },
  });
  await call(ci, "POST", "/api/v1/devsecops/vuln-reports", {
    format: "regia.devsecops/v1",
    service,
    version: "1.0.0",
    scanner: "grype",
    scanned_at: at,
    vulnerabilities: [
      {
        id: `CVE-2026-8${tag.replace(/\D/g, "").padEnd(4, "7").slice(0, 4)}`,
        severity: "high",
        package: "lodash",
        version: "4.17.20",
        layer: "app",
      },
    ],
  });
  await ci.dispose();

  // --- Dalla pagina Vulnerabilità alla lista di controllo.
  await login(page, "admin");
  await page.goto("/devsecops/vulnerabilities");
  await page.getByTestId("vai-prepara").click();
  await expect(page).toHaveURL(/\/devsecops\/vulnerabilities\/prepare$/);
  await expect(page.getByRole("heading", { level: 1, name: "Prepara le vulnerabilità" })).toBeVisible();
  const sentence = (testid: string) =>
    page
      .getByTestId(testid)
      .getByText(/mandano tutto quello che serve|manda tutto quello che serve/)
      .innerText();

  // --- L'applicazione con i cinque passi: rilascio fatto, scansione settimanale da fare.
  const app = page.getByTestId("prepara-app").filter({ hasText: name });
  await expect(app).toHaveCount(1);
  await expect(app.getByTestId("prepara-passo")).toHaveCount(5);
  // Le vulnerabilità e il rilascio arrivano, ma non si sa dove gira: manca una parte, e i passi facoltativi stanno a parte.
  const verdict = app.getByTestId("prepara-giudizio");
  await expect(verdict).toHaveAttribute("data-state", "part");
  await expect(verdict).toContainText("Non sappiamo dove gira o chi la raggiunge.");
  await expect(app).toContainText("Si può fare anche");
  // Con molte applicazioni i passi sono ripiegati: si aprono dalla matrice in cima (o sono già aperti).
  if (!(await app.locator('[data-passo="release_scan"]').isVisible())) await app.getByTestId("prepara-apri").click();
  await expect(app.locator('[data-passo="release_scan"]')).toBeVisible();
  await expect(app.locator('[data-passo="release_scan"]')).toHaveAttribute("data-stato", "done");
  const settimanale = app.locator('[data-passo="weekly_scan"]');
  await expect(settimanale).toHaveAttribute("data-stato", "todo");
  await expect(settimanale).toContainText("Finora sono arrivate solo le scansioni fatte al rilascio.");

  // --- Solo quelle che non mandano tutto: l'applicazione resta.
  await page.getByLabel("Solo quelle che non mandano tutto").check();
  await expect(app).toHaveCount(1);

  // --- I dettagli tecnici sono ripiegati; l'esempio per il job settimanale è lì dentro.
  const technical = settimanale.locator("details").first();
  await expect(technical).not.toHaveAttribute("open", /.*/);
  await technical.locator("summary").click();
  await expect(technical.getByTestId("pezzo-codice")).toContainText("scan --dir .");

  await networkStalled(page);
  expect(await axeSerious(page, '[data-testid="prepara-vulnerabilita"]'), "accessibilità della pagina").toEqual([]);

  // --- Il pulsante del passo porta alla pagina dei token personali.
  await settimanale.getByRole("link", { name: "Crea il token per il CI" }).click();
  await expect(page).toHaveURL(/\/profile$/);

  // --- «Collegamenti» dice la stessa frase, con gli stessi numeri, e lo stesso motivo. Le altre prove possono
  // registrare un'applicazione fra una lettura e l'altra: si rileggono tutte e due.
  const health = page.getByTestId("salute-collegamenti");
  await expect(async () => {
    await page.goto("/devsecops/vulnerabilities/prepare");
    const here = await sentence("prepara-riepilogo");
    await page.goto("/settings/links?state=part");
    expect(await sentence("salute-collegamenti")).toBe(here);
  }).toPass({ timeout: 45_000 });
  await health.getByRole("searchbox").fill(name);
  await expect(health.getByRole("listitem").filter({ hasText: name })).toContainText(
    "Non sappiamo dove gira o chi la raggiunge.",
  );
});

test("prepara le vulnerabilità: il pezzo per la pipeline cambia con il sistema e non mostra il token", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  const tag = Date.now().toString(36).toUpperCase().slice(-5) + Math.floor(Math.random() * 100);
  const code = `PZ${tag}`;
  const name = uniq("Magazzino");
  const svc = `magazzino-${tag.toLowerCase()}`;

  // --- Dati: un'applicazione con un servizio rilasciato (scansione settimanale da fare).
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const imp = await call<{ created: number }>(req, "POST", "/api/v1/architecture/applications/import", {
    csv: `codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n${code};${name};media;no;nessuno;Team ${code};\n`,
  });
  expect(imp.created, "applicazione importata").toBe(1);
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${code}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const service = { name: svc, repository: `shop/${svc}`, application: code };
  await call(ci, "POST", "/api/v1/devsecops/releases", {
    format: "regia.devsecops/v1",
    service,
    version: "1.0.0",
    environment: "prod",
    at: new Date(Date.now() - 3 * 86_400_000).toISOString(),
  });
  await ci.dispose();

  // --- I dettagli tecnici del passo settimanale, il sistema GitLab CI.
  await login(page, "admin");
  await page.goto("/devsecops/vulnerabilities/prepare");
  const app = page.getByTestId("prepara-app").filter({ hasText: name });
  if (!(await app.locator('[data-passo="weekly_scan"]').isVisible())) await app.getByTestId("prepara-apri").click();
  const passo = app.locator('[data-passo="weekly_scan"]');
  await passo.locator("details").first().locator("summary").click();
  await scegli(passo.getByLabel("Sistema di CI"), "GitLab CI");
  const codice = passo.getByTestId("pezzo-codice");
  await expect(codice).toContainText("regia.gitlab-ci.yml");
  await expect(codice).toContainText(".regia-scan");
  await expect(codice).toContainText(new URL(baseURL!).origin);
  await expect(codice).toContainText(svc);
  await expect(codice).not.toContainText(/REGIA_TOKEN\s*[:=]\s*[^\s#]/);
  await expect(passo.getByTestId("pezzo-copia")).toBeVisible();
});
