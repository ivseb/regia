// Operazioni fuori produzione (internal/modules/devsecops/ops/ops.go, pages/vulnerabilities/Operations.tsx e
// AllowedActions.tsx), con il motore simulato del server di sviluppo: senza credenziale il
// pulsante «Prepara la correzione» è spento e dice perché; la sicurezza imposta la credenziale e
// approva il file in Configurazione → Vulnerabilità; il pulsante si accende, la richiesta parte e
// compare nella cronologia con i dettagli tecnici chiusi; una richiesta verso la produzione resta
// tra le fermate con il motivo.
import { test, expect, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import { apiAs, call, login, uniq } from "../fixtures";
import { networkStalled } from "../fixtures";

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

type Action = { id: string; name: string; kind: string; enabled: boolean; state: string; files: { sha: string }[] };

test("operazioni: credenziale assente, approvazione del file, avvio, cronologia e produzione respinta", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  const tag = Date.now().toString(36).toUpperCase().slice(-5) + Math.floor(Math.random() * 100);
  const digits = tag.replace(/\D/g, "").padEnd(5, "4").slice(0, 5);
  const cve = `CVE-2026-7${digits}`;
  const code = `OP${tag}`;
  const svc = `magazzino-${tag.toLowerCase()}`;
  const fixName = uniq("Prepara la correzione");

  // --- Dati: un'applicazione con un servizio in collaudo e in produzione e una CVE alta.
  const { req } = await apiAs(playwright, baseURL!, "admin");
  await call(req, "POST", "/api/v1/architecture/applications/import", {
    csv: `codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n${code};${uniq("Magazzino")};media;no;interni;Team ${code};\n`,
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
    environment: "staging",
    at,
  });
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
    vulnerabilities: [{ id: cve, severity: "high", package: "lodash", version: "4.17.20", layer: "app" }],
  });
  await ci.dispose();
  await expect
    .poll(
      async () => (await call<{ total: number }>(req, "GET", `/api/v1/devsecops/vuln/items?q=${cve}&stage=all`)).total,
      { timeout: 20_000 },
    )
    .toBe(1);

  // --- Catalogo: le azioni di altre prove (o della demo) si spengono; limiti larghi; una nuova
  // «Prepara la correzione» simulata, senza credenziale.
  const cat = await call<{ items: Action[] }>(req, "GET", "/api/v1/devsecops/ops/catalog");
  for (const a of cat.items.filter((x) => x.enabled))
    await call(req, "PATCH", `/api/v1/devsecops/ops/catalog/${a.id}`, { enabled: false });
  await call(req, "PUT", "/api/v1/devsecops/ops/settings", {
    per_service_hour: 100,
    per_tenant_hour: 10000,
    window_minutes: 30,
  });
  await call(req, "POST", "/api/v1/devsecops/ops/catalog", {
    kind: "prepare_fix",
    name: fixName,
    engine: "simulated",
    workflow: "regia-fix.yml",
    ref: "main",
  });

  // --- Nel dettaglio della vulnerabilità il pulsante è spento e dice perché.
  await login(page, "admin");
  await page.goto(`/devsecops/vulnerabilities?q=${cve}`);
  const voce = page.locator("li").filter({ has: page.getByRole("button", { name: new RegExp(cve) }) });
  await voce.getByRole("button", { name: new RegExp(cve) }).click();
  const start = voce.getByTestId("operazione-prepare_fix");
  await expect(start.getByRole("button", { name: "Prepara la correzione" })).toBeDisabled();
  await expect(start).toContainText("Regia qui può solo leggere: manca la credenziale per avviare.");

  // --- Configurazione → Vulnerabilità → Azioni consentite: credenziale, verifica, approvazione.
  await page.goto("/settings/vulnerabilities?tab=actions");
  const sezione = page.getByTestId("azioni-consentite");
  const azione = sezione.getByTestId("azione-consentita").filter({ hasText: fixName });
  await expect(azione).toHaveAttribute("data-stato", "read_only");
  await expect(azione.getByTestId("credenziale")).toHaveText("Non impostata");
  await azione.getByText("Modifica", { exact: true }).click();
  await azione.getByLabel("Credenziale di avvio").fill("token-di-avvio-e2e");
  await azione.getByRole("button", { name: "Salva", exact: true }).click();
  await expect(azione.getByTestId("credenziale")).toContainText("Impostata");
  await expect(azione).not.toContainText("token-di-avvio-e2e");
  await expect(azione).toHaveAttribute("data-stato", "unapproved");
  await azione.getByRole("button", { name: "Verifica i file" }).click();
  const toApprove2 = azione.getByTestId("da-approvare");
  await expect(toApprove2).toContainText(svc);
  await networkStalled(page);
  expect(await axeSerious(page, '[data-testid="azioni-consentite"]'), "accessibilità delle azioni consentite").toEqual(
    [],
  );
  await toApprove2.getByRole("button", { name: "Approva" }).first().click();
  await expect(azione).toHaveAttribute("data-stato", "ready");

  // --- Il pulsante si accende: la conferma spiega che non tocca la produzione, la richiesta parte.
  await page.goto(`/devsecops/vulnerabilities?q=${cve}`);
  await voce.getByRole("button", { name: new RegExp(cve) }).click();
  await start.getByRole("button", { name: "Prepara la correzione" }).click();
  const dialogo = page.getByRole("dialog", { name: "Prepara la correzione" });
  await expect(dialogo).toContainText("non tocca la produzione");
  await expect(dialogo).toContainText(svc);
  await dialogo.getByRole("button", { name: "Avvia" }).click();
  const esito = start.getByRole("status");
  await expect(esito).toContainText(/Richiesta OP-\d+ avviata\./);
  const op = /OP-\d+/.exec((await esito.textContent()) ?? "")![0];
  await expect(start.getByRole("link", { name: op })).toBeVisible();
  // Già chiesta: il pulsante non ne offre una seconda e dice quale richiesta aspettare.
  await expect(start.getByTestId("gia-chiesta")).toContainText(op);
  await expect(start.getByRole("button", { name: "Prepara la correzione" })).toBeDisabled();

  // --- Verso la produzione: respinta con il motivo, e resta nel registro.
  const finding = (
    await call<{ items: { id: string }[] }>(req, "GET", `/api/v1/devsecops/vuln/items?q=${cve}&stage=all`)
  ).items[0].id;
  const r = await req.fetch("/api/v1/devsecops/ops/requests", {
    method: "POST",
    data: { kind: "prepare_fix", finding, environment: "prod" },
  });
  expect(r.status()).toBe(422);
  expect((await r.json()).code).toBe("validation.devsecops.ops_production");
  await req.dispose();

  // --- La cronologia: l'operazione in corso, i dettagli tecnici chiusi; la respinta tra le fermate.
  await start.getByRole("link", { name: op }).click();
  await expect(page).toHaveURL(new RegExp(`view=operations.*op=${op}|op=${op}.*view=operations`));
  const riga = page.getByTestId("riga-operazione").filter({ hasText: op });
  await expect(riga).toContainText("Prepara la correzione");
  await expect(riga).toContainText("In corso");
  await expect(riga).toContainText(cve);
  const technical = riga.locator("details");
  await expect(technical.getByText("regia/op-", { exact: false })).toBeHidden();
  await technical.getByText("Dettagli tecnici").click();
  await expect(technical).toContainText(`regia/op-${op.slice(3)}`);
  await networkStalled(page);
  expect(await axeSerious(page, '[data-testid="operazioni"]'), "accessibilità della cronologia").toEqual([]);
  await page
    .getByRole("group", { name: "Stato delle operazioni" })
    .getByRole("button", { name: /^Fermate/ })
    .click();
  const stalled = page.getByTestId("riga-operazione").filter({ hasText: svc });
  await expect(stalled).toHaveCount(1);
  await expect(stalled).toContainText("Respinta");
  await expect(stalled).toContainText("passa solo dal cancello di rilascio");
});
