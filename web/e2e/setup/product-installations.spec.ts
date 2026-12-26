// Un prodotto di terze parti, più installazioni (internal/modules/devsecops/deploy/products.go,
// pages/devsecops/GatherProduct.tsx): tre applicazioni create dall'inventario per lo stesso software si
// riuniscono in una, con l'anteprima; quelle rimaste vuote dicono dove sono finite. Larga e stretta.
import { test, expect } from "@playwright/test";
import { apiAs, call, login } from "../fixtures";

test("software di terze parti: riunisce le copie dello stesso prodotto, con anteprima, versioni diverse e rimando", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  const tag = Math.random()
    .toString(36)
    .replace(/[^a-z]/g, "")
    .slice(0, 5)
    .padEnd(5, "x");
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${tag}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const at = new Date(Date.now() - 2 * 86_400_000).toISOString();
  const nodi = ["uno", "due", "tre"].map((n, i) => ({
    code: `ND${tag}${i + 1}`.toUpperCase(),
    name: `Nodo ${n} ${tag}`,
    svc: `nodo-${n}-${tag}`,
    version: i < 2 ? "8.4.1" : "8.3.0",
    key: "",
  }));
  for (const n of nodi) {
    n.key = (
      await call<{ key: string }>(req, "POST", "/api/v1/architecture/applications", {
        name: n.name,
        code: n.code,
        origin: "third_party",
      })
    ).key;
    const service = { name: n.svc, application: n.code };
    await call(ci, "POST", "/api/v1/devsecops/deployments", {
      format: "regia.devsecops/v1",
      service,
      version: n.version,
      environment: "prod",
      status: "succeeded",
      at,
    });
    await call(ci, "POST", "/api/v1/devsecops/vuln-reports", {
      format: "regia.devsecops/v1",
      service,
      version: n.version,
      scanned_at: new Date().toISOString(),
      report: {
        matches: [
          {
            vulnerability: { id: "CVE-2026-71001", severity: "Critical", knownExploited: [{ cve: "CVE-2026-71001" }] },
            artifact: { name: "hypervisor", version: "8", type: "go-module", purl: "pkg:github/esempio/hypervisor@8" },
          },
        ],
      },
    });
  }

  await login(page, "admin");
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(`/e/${nodi[0].key}?tab=security`);
  const scheda = page.getByTestId("scheda-terzeparti");
  await scheda.getByRole("button", { name: "Riunisci altre copie di questo prodotto" }).click();
  const form = page.getByTestId("riunisci");
  const conferma = form.getByRole("button", { name: `Riunisci in «${nodi[0].name}»` });
  await expect(conferma).toBeDisabled();
  await form.getByRole("combobox", { name: "Applicazioni da riunire qui" }).click();
  for (const n of nodi.slice(1)) await page.getByRole("option", { name: new RegExp(n.name) }).click();
  await page.keyboard.press("Escape");
  await expect(page.getByTestId("riunisci-anteprima")).toContainText(`passa il servizio ${nodi[1].svc}`);
  await expect(page.getByTestId("riunisci-anteprima")).toContainText(`passa il servizio ${nodi[2].svc}`);
  for (const width of [1440, 375]) {
    await page.setViewportSize({ width, height: 900 });
    await form.scrollIntoViewIfNeeded();
    await page.screenshot({ path: `test-results/prodotto-anteprima-${width}.png` });
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth),
    ).toBeLessThanOrEqual(0);
  }
  await page.setViewportSize({ width: 1440, height: 900 });
  await conferma.click();

  // --- Un prodotto, tre installazioni: le versioni diverse si vedono, la stessa CVE è una riga sola.
  await expect(page.getByTestId("terzeparti-versioni-diverse")).toContainText(
    "8.4.1 su 2 installazioni, 8.3.0 su 1 installazione",
  );
  const prima = scheda.getByRole("listitem").filter({ hasText: "CVE-2026-71001" });
  await expect(prima).toHaveCount(1);
  await expect(prima).toContainText(nodi[1].svc);
  for (const width of [1440, 375]) {
    await page.setViewportSize({ width, height: 900 });
    await scheda.scrollIntoViewIfNeeded();
    await page.screenshot({ path: `test-results/prodotto-riunito-${width}.png`, fullPage: true });
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth),
    ).toBeLessThanOrEqual(0);
  }
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(`/e/${nodi[0].key}?tab=production`);
  for (const n of nodi) await expect(page.getByTestId(`installazione-${n.svc}-prod`)).toContainText(n.version);

  // --- L'applicazione riunita rimanda al prodotto.
  await page.goto(`/e/${nodi[1].key}`);
  await expect(page.getByTestId("riunita-in").getByRole("link", { name: nodi[0].name })).toBeVisible();
  await expect(page.getByText("Nessun servizio collegato: rilasci e vulnerabilità non si leggono")).toHaveCount(0);
  await page.screenshot({ path: "test-results/prodotto-rimando-1440.png" });
  await ci.dispose();
  await req.dispose();
});
