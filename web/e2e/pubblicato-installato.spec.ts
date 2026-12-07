// Pubblicato e installato sono due fatti diversi (migrazione 0300, internal/modules/devsecops/envmatrix.go
// e plans.go, pages/devsecops/MatriceAmbienti.tsx, pages/Rilasci.tsx): un'applicazione ha solo una versione
// pubblicata e non risulta in nessun ambiente; un'altra è pubblicata e gira in due ambienti, e li mostra
// entrambi. Larga e stretta, senza scorrere la pagina di lato.
import { test, expect } from "@playwright/test";
import { apiAs, call, login, uniq } from "./fixtures";

test("una versione solo pubblicata non risulta in nessun ambiente; una installata in due li mostra entrambi", async ({ page, playwright, baseURL }) => {
  const tag = Math.random().toString(36).replace(/[^a-z]/g, "").slice(0, 5).padEnd(5, "x");
  const ferma = { code: `PF${tag}`.toUpperCase(), name: uniq("Gestore"), svc: `gestore-${tag}` };
  const gira = { code: `PG${tag}`.toUpperCase(), name: uniq("Cabina"), svc: `cabina-${tag}` };
  const { req } = await apiAs(playwright, baseURL!, "admin");
  for (const a of [ferma, gira]) await call(req, "POST", "/api/v1/architecture/applications", { name: a.name, code: a.code });
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", { name: `CI ${tag}`, scopes: ["devsecops.write"] });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const ago = (d: number) => new Date(Date.now() - d * 86_400_000).toISOString();
  const format = "regia.devsecops/v1";
  for (const a of [ferma, gira]) await call(ci, "POST", "/api/v1/devsecops/releases", { format, service: { name: a.svc, application: a.code }, version: "0.1.0", at: ago(5) });
  for (const environment of ["staging", "prod"])
    await call(ci, "POST", "/api/v1/devsecops/deployments", { format, service: { name: gira.svc }, version: "0.1.0", environment, status: "succeeded", at: ago(3) });

  await login(page, "admin");
  for (const width of [1440, 375]) {
    await page.setViewportSize({ width, height: 900 });

    // --- La matrice: la versione ferma sta solo nella colonna «Pubblicata».
    await page.goto("/devsecops/applicazioni");
    await page.getByRole("searchbox").last().fill(tag);
    const pub = page.getByTestId(`pubblicata-${ferma.svc}`);
    await expect(pub).toContainText("0.1.0");
    // Una volta per quella ferma, due per quella che gira in due ambienti (che nella sua colonna non c'è).
    await expect(page.getByText("0.1.0", { exact: true })).toHaveCount(3);
    await expect(page.getByTestId(`pubblicata-${gira.svc}`).filter({ hasText: "0.1.0" })).toHaveCount(0);
    await pub.scrollIntoViewIfNeeded();
    await page.screenshot({ path: `test-results/pubblicato-matrice-${width}.png`, fullPage: true });

    // --- I rilasci: una riga per versione, con dove gira. Quella che gira in prod è «In produzione».
    await page.goto("/rilasci?stato=published");
    await expect(page.getByRole("row").filter({ hasText: ferma.svc })).toHaveCount(1);
    await expect(page.getByRole("row").filter({ hasText: gira.svc })).toHaveCount(0);
    await page.goto("/rilasci");
    await expect(page.getByRole("row").filter({ hasText: ferma.svc })).toContainText("non risulta installata");
    const row = page.getByRole("row").filter({ hasText: gira.svc });
    await expect(row).toHaveCount(1);
    await expect(row).toContainText(/gira in .*(staging.*prod|prod.*staging)/);
    await page.screenshot({ path: `test-results/pubblicato-rilasci-${width}.png`, fullPage: true });
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  }

  // --- La pagina del rilascio dice che è pubblicata, non «in prod».
  await page.getByRole("row").filter({ hasText: ferma.svc }).getByRole("link").first().click();
  await expect(page.getByText(/Il rilascio non dice in quale ambiente/)).toBeVisible();
  await ci.dispose();
  await req.dispose();
});
