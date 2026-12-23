// DevSecOps → Ambienti → Indirizzi e installazioni (pages/devsecops/InstallationsList.tsx): l'elenco di tutta l'organizzazione, con
// ricerca per indirizzo, filtri, esposizione da completare sul posto e le dismesse a richiesta. Larga e stretta.
import { test, expect } from "@playwright/test";
import { apiAs, call, login, scegli, uniq } from "../fixtures";

test("elenco delle installazioni: dal menu, ricerca, esposizione, dismesse, e la scheda dell'applicazione", async ({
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
  const code = `EL${tag}`.toUpperCase();
  const svc = `vetrina-${tag}`;
  const nome = uniq("Vetrina");
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const app = await call<{ key: string }>(req, "POST", "/api/v1/architecture/applications", { name: nome, code });
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${tag}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const ago = (d: number) => new Date(Date.now() - d * 86_400_000).toISOString();
  const base = { format: "regia.devsecops/v1", service: { name: svc, application: code }, status: "succeeded" };
  await call(ci, "POST", "/api/v1/devsecops/deployments", {
    ...base,
    version: "2.1.0",
    environment: "staging",
    at: ago(2),
  });
  await call(ci, "POST", "/api/v1/devsecops/deployments", {
    ...base,
    version: "2.0.0",
    environment: "prod",
    at: ago(4),
    url: `https://${svc}.example/accesso`,
  });

  await login(page, "admin");
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto("/devsecops");
  await page.getByRole("navigation", { name: "Dettagli tecnici" }).getByRole("link", { name: "Ambienti" }).click();
  await page.getByTestId("vai-installazioni").click();
  await expect(page).toHaveURL(/\/devsecops\/environments\?view=installations$/);
  const elenco = page.getByTestId("elenco-installazioni");
  const cerca = elenco.getByRole("searchbox");
  const prod = page.getByTestId(`installazione-${svc}-prod`);
  const staging = page.getByTestId(`installazione-${svc}-staging`);

  // --- L'indirizzo si cerca come il nome.
  await cerca.fill(`${svc}.example`);
  await expect(prod).toContainText("2.0.0");
  await expect(staging).toHaveCount(0);
  await cerca.fill(svc);
  await expect(staging).toContainText("indirizzo non indicato");
  await expect(elenco.getByRole("status")).toHaveText("2 installazioni");

  // --- L'esposizione si completa da qui, e il filtro la trova.
  await page.getByRole("button", { name: `Modifica ${svc} in prod` }).click();
  await scegli(elenco.getByRole("row").getByRole("combobox", { name: "Esposizione" }), { value: "internet" });
  await page.screenshot({ path: "test-results/elenco-installazioni-modifica-1440.png" });
  await elenco.getByRole("button", { name: "Salva" }).click();
  await expect(prod).toContainText("Su Internet");
  await scegli(elenco.getByRole("combobox", { name: "Esposizione" }), { value: "none" });
  await expect(prod).toHaveCount(0);
  await expect(staging).toBeVisible();
  await scegli(elenco.getByRole("combobox", { name: "Esposizione" }), { value: "" });
  await expect(prod).toBeVisible();

  for (const width of [1440, 375]) {
    await page.setViewportSize({ width, height: 900 });
    await expect(prod).toBeVisible();
    await page.screenshot({ path: `test-results/elenco-installazioni-${width}.png`, fullPage: true });
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth),
    ).toBeLessThanOrEqual(0);
  }
  await page.setViewportSize({ width: 1440, height: 900 });

  // --- Le dismesse escono dall'elenco e tornano a richiesta.
  const { items } = await call<{ items: { id: string; environment: string }[] }>(
    req,
    "GET",
    `/api/v1/devsecops/installations?q=${svc}`,
  );
  await call(req, "PATCH", `/api/v1/devsecops/installations/${items.find((i) => i.environment === "staging")!.id}`, {
    retired: true,
    reason: "Ambiente spento",
  });
  await page.reload();
  await cerca.fill(svc);
  await expect(elenco.getByRole("status")).toHaveText("1 installazione");
  await elenco.getByLabel("Anche le dismesse").check();
  await expect(staging).toContainText(/dismessa (il |l')/);

  // --- Il nome porta alle installazioni dell'applicazione.
  await prod.getByRole("link", { name: nome }).click();
  await expect(page).toHaveURL(new RegExp(`/e/${app.key}\\?tab=production`));
  await expect(page.getByTestId("installazioni")).toBeVisible();
  await ci.dispose();
  await req.dispose();
});
