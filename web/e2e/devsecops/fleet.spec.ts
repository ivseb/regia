// Mappa, Applicazioni e scheda (pages/fleet): un'applicazione corretta in produzione ma non in collaudo, una che manda
// solo i controlli e non è ancora pubblicata, e gli stessi numeri nelle tre pagine.
import { test, expect } from "@playwright/test";
import { apiAs, call, login, scegli, uniq } from "../fixtures";

test("dalla mappa all'elenco alla scheda: gli stessi problemi, in ogni ambiente", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  const tag = Math.random()
    .toString(36)
    .replace(/[^a-z]/g, "")
    .slice(0, 6)
    .padEnd(6, "x");
  const code = `FL${tag}`.toUpperCase();
  const [shop, draft] = [uniq("Negozio"), uniq("Bozza")];
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const make = (name: string, c: string) =>
    call<{ key: string; id: string }>(req, "POST", "/api/v1/architecture/applications", {
      name,
      code: c,
      criticality: "high",
    });
  const site = await make(shop, code);
  const fresh = await make(draft, `${code}B`);
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${tag}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const hours = (n: number) => new Date(Date.now() - n * 3_600_000).toISOString();
  const service = (c: string) => ({ name: `${c.toLowerCase()}-api`, repository: `shop/${c}`, application: c });
  const vuln = {
    id: `CVE-2026-${10000 + Math.floor(Math.random() * 89999)}`,
    severity: "critical",
    package: `lib-${tag}`,
    version: "1.0",
    fixed_in: "1.1",
    layer: "app",
  };
  const report = (c: string, version: string, at: string, vulnerabilities: unknown[]) =>
    call(ci, "POST", "/api/v1/devsecops/vuln-reports", {
      format: "regia.devsecops/v1",
      service: service(c),
      version,
      scanner: "grype",
      scanned_at: at,
      vulnerabilities,
    });
  const deploy = (version: string, environment: string, at: string) =>
    call(ci, "POST", "/api/v1/devsecops/deployments", {
      format: "regia.devsecops/v1",
      service: service(code),
      version,
      environment,
      at,
      status: "succeeded",
      exposure: "internet",
    });
  await deploy("1.0.0", "staging", hours(30));
  await deploy("1.0.0", "prod", hours(29));
  await report(code, "1.0.0", hours(28), [vuln]);
  await report(`${code}B`, "0.1.0", hours(20), [{ ...vuln, package: `bozza-${tag}` }]);
  await ci.dispose();

  await login(page, "admin");
  await page.goto(`/devsecops/map?q=${tag}`);
  const tile = page.getByTestId(`tile-${site.key}`);
  await expect(tile).toContainText(`Aggiornare lib-${tag} alla 1.1`);
  await expect(page.getByTestId("group-internet")).toContainText(shop);
  await expect(page.getByTestId("group-development").getByTestId(`tile-${fresh.key}`)).toContainText(
    "prima di pubblicarla",
  );
  // Il filtro per ambiente: in collaudo la bozza non c'è.
  await scegli(page.getByRole("combobox", { name: "Ambiente" }), { value: "staging" });
  await expect(page.getByTestId(`tile-${fresh.key}`)).toHaveCount(0);
  await expect(tile).toBeVisible();

  await page.goto(`/devsecops/applications?q=${tag}`);
  const row = page.getByTestId(`app-${site.key}`);
  await expect(row).toContainText("Chiude 1 problema grave.");
  await expect(row).toContainText("Aperta a Internet");
  await scegli(page.getByRole("combobox", { name: "Raggruppa per" }), { value: "fix" });
  await expect(page.getByTestId(`group-fix:lib-${tag}`)).toContainText(shop);
  await row.getByRole("link", { name: shop }).click();

  await expect(page.getByRole("heading", { level: 1, name: shop })).toBeVisible();
  await expect(page.getByTestId("fleet-facts")).toContainText("Aperta a Internet");
  const todo = page.getByTestId("fleet-todo");
  await expect(todo).toContainText(`Aggiornare lib-${tag} alla 1.1`);
  await expect(todo).toContainText("Chiude 1 problema grave in Produzione e staging.");
  await todo.getByText("Il problema in dettaglio").click();
  await expect(todo).toContainText(vuln.id);
  await expect(page.getByTestId("fleet-about")).toBeVisible();

  // La non pubblicata: niente ambienti, ma si sa già che cosa correggere.
  await page.goto(`/devsecops/applications/${fresh.key}`);
  await expect(page.getByTestId("fleet-facts")).toContainText("Non ancora");
  await expect(page.getByTestId("fleet-todo")).toContainText(`Aggiornare bozza-${tag} alla 1.1`);
  await req.dispose();
});

test("con Architettura spenta mappa, elenco, azioni e scheda restano intere", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  await login(page, "admin");
  await page.route("**/api/v1/me", async (route) => {
    const r = await route.fetch();
    const me = await r.json();
    me.active_tenant.modules = { ...me.active_tenant.modules, architecture: false };
    await route.fulfill({ response: r, json: me });
  });
  for (const [path, id] of [
    ["/devsecops/map", "fleet-map"],
    ["/devsecops/applications", "fleet-list"],
    ["/devsecops/actions", "actions"],
    ["/devsecops/pipeline", "pannello-pipeline"],
    ["/devsecops/applications/ARC-1", "percorso-applicazione"],
  ]) {
    await page.goto(path);
    await expect(page.getByTestId(id)).toBeVisible();
    await expect(page.getByRole("alert")).toHaveCount(0);
  }
  await expect(page.getByTestId("fleet-about")).toBeVisible();
  await req.dispose();
});
