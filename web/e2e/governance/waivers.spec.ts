// Deroghe ed eccezioni uniformi (docs/waivers.md): dalla pagina delle vulnerabilità si chiede un piano di rimedio a
// tappe invece di un'eccezione; il registro lo mostra con il tipo e le tappe; la coda unica «Scadenze» si apre anche
// a 375 px. Classi, rinnovi con massimo, coda e ratifica li prova internal/itest/governance_waivers_uniform_test.go.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, networkStalled, uniq } from "../fixtures";

test("chiedo un piano di rimedio a tappe e lo ritrovo nel registro delle eccezioni", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  const tag = Date.now().toString(36).toUpperCase().slice(-5) + Math.floor(Math.random() * 100);
  const digits = tag.replace(/\D/g, "").padEnd(5, "7").slice(0, 5);
  const cve = `CVE-2026-7${digits}`;
  const code = `PR${tag}`;
  const svc = `polizze-${tag.toLowerCase()}`;

  // --- Dati: un'applicazione con un servizio in produzione e una CVE alta.
  const { req } = await apiAs(playwright, baseURL!, "admin");
  await call(req, "POST", "/api/v1/architecture/applications/import", {
    csv: `codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n${code};${uniq("Polizze")};alta;no;personali;Team ${code};\n`,
  });
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${code}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const service = { name: svc, repository: `polizze/${svc}`, application: code };
  const at = new Date(Date.now() - 86_400_000).toISOString();
  await call(ci, "POST", "/api/v1/devsecops/releases", {
    format: "regia.devsecops/v1",
    service,
    version: "2.0.0",
    environment: "prod",
    at,
  });
  await call(ci, "POST", "/api/v1/devsecops/vuln-reports", {
    format: "regia.devsecops/v1",
    service,
    version: "2.0.0",
    scanner: "grype",
    scanned_at: at,
    vulnerabilities: [{ id: cve, severity: "high", package: "jackson-databind", version: "2.15.0", layer: "app" }],
  });
  await ci.dispose();
  await expect
    .poll(
      async () => (await call<{ total: number }>(req, "GET", `/api/v1/devsecops/vuln/items?q=${cve}&stage=all`)).total,
      { timeout: 20_000 },
    )
    .toBe(1);
  await req.dispose();

  // --- Dalla pagina: seleziono la CVE e chiedo un piano di rimedio con una tappa.
  await login(page, "admin");
  await page.goto(`/devsecops/vulnerabilities?q=${cve}`);
  await page.getByRole("checkbox", { name: `Seleziona ${cve}` }).check();
  await page.getByRole("button", { name: "Chiedi eccezione…" }).click();
  const dlg = page.getByRole("dialog");
  await dlg.getByRole("radio", { name: /Piano di rimedio/ }).check();
  await expect(dlg.getByText("Data obiettivo", { exact: true })).toBeVisible();
  await dlg
    .getByLabel("Motivazione")
    .fill("La libreria si aggiorna con il rilascio di marzo, insieme al cambio del framework.");
  await dlg.getByLabel(/Tappa 1/).fill("Aggiornare jackson-databind in collaudo");
  await dlg.getByRole("button", { name: "Chiedi l'approvazione" }).click();
  await expect(dlg).toBeHidden();

  // --- Il registro lo mostra come piano, con la tappa.
  await page.goto("/devsecops/vulnerabilities?view=exceptions");
  const riga = page
    .getByRole("listitem")
    .filter({ has: page.getByRole("list", { name: "Tappe del piano" }) })
    .filter({ hasText: "Aggiornare jackson-databind in collaudo" })
    .first();
  await expect(riga).toBeVisible();
  await expect(riga).toContainText("Piano di rimedio");
  await expect(riga.getByRole("list", { name: "Tappe del piano" })).toBeVisible();
});

test("a 375 px la coda delle scadenze si legge senza scorrimento orizzontale", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 800 });
  await login(page, "admin");
  await page.goto("/deadlines");
  await expect(page.getByRole("heading", { name: "Scadenze" }).first()).toBeVisible();
  await networkStalled(page);
  await expectNoHorizontalScroll(page);
});
