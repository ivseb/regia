// Database usa e getta creato da global-setup. Non accetta server o dati esterni.
import { test, expect } from "@playwright/test";
import { call, login } from "./fixtures";
import { misuraLeggibilita } from "./leggibilita";

test.skip(process.env.E2E_VOLUME !== "1", "Ambiente separato del job Volumi");
test.beforeEach(async ({ page }) => {
  const me = await login(page, "admin");
  expect(me.tenants.find((t) => t.slug === "demo")?.name).toBe("Assicurazioni Scala · Collaudo");
});

test("in fondo allo storico ritrovo la versione, il change e il piano", async ({ page }) => {
  test.setTimeout(110000);
  await page.goto("/rilasci?elenco=true");
  await expect(page.locator("main tbody tr")).toHaveCount(25);
  await page.getByTestId("page-controls").getByRole("button", { name: "Avanti" }).click();
  await expect(page).toHaveURL(/pagina=2/);
  const field = page.getByRole("searchbox", { name: "Versione, servizio o applicazione" });
  await field.fill("storico-5000");
  await field.press("Enter");
  await expect(page.locator("main tbody")).toContainText("storico-5000");
  await expect(page).not.toHaveURL(/pagina=2/);
  await page.getByTestId("filtro-applicazione").click();
  const list = page.getByRole("listbox");
  await expect(list).toBeVisible();
  expect(await list.getByRole("option").count()).toBeLessThanOrEqual(80);
  await page.keyboard.type("SC-500");
  await expect(list.getByRole("option", { name: /SC-500/ })).toBeVisible();
  await page.keyboard.press("Escape");
  await page.goto("/change/calendario?vista=registro&filtro=conclusi");
  const entries = page.getByTestId("change-register");
  await expect(entries.getByRole("link")).toHaveCount(25);
  await entries.getByRole("button", { name: "Avanti" }).click();
  await expect(entries.getByRole("status")).toContainText("Pagina 2");
  await entries.getByRole("searchbox").fill("CHG-130000");
  await entries.getByRole("searchbox").press("Enter");
  await expect(entries.getByRole("link")).toHaveCount(1);
  await expect(entries.getByRole("link")).toContainText("CHG-130000");
  await page.goto("/rilasci?vista=pianificazione&filtro=piano-500");
  await expect(page.locator("main article")).toContainText("piano-500");
  const exact = await call(page.request, "GET", "/api/v1/devsecops/releases?change=CHG-10050&exact=1");
  expect(exact.items).toHaveLength(0);
});

test("il filtro cerca anche oltre la prima pagina di catalogo, progetti e dipendenze", async ({ page }) => {
  for (const [path, q, example] of [
    ["architecture/applications", "ARC-100500", "SC-500"],
    ["projects", "PRJ-101500", "PRJ-101500"],
    ["architecture/relations?category=dependency", "ARC-100500", "SC-500"],
  ]) {
    const url = "/api/v1/" + path + (path.includes("?") ? "&" : "?") + "limit=25";
    const first = await call(page.request, "GET", url);
    const more = await call(page.request, "GET", url + "&offset=25");
    expect(first.more).toBe(true);
    const unique = new Set([...first.items, ...more.items].map((x) => x.id));
    expect(unique.size).toBe(50);
    const found = await call(page.request, "GET", url + "&q=" + q);
    expect(JSON.stringify(found.items)).toContain(example);
  }
});

for (const path of [
  "/rilasci",
  "/rilasci?vista=pianificazione",
  "/architettura",
  "/architettura/dipendenze",
  "/architettura/razionalizzazione",
  "/architettura/continuita/bia",
  "/architettura/capability",
  "/configurazione/persone",
  "/configurazione/collegamenti",
  "/configurazione/devsecops",
  "/devsecops/vulnerabilita/prepara",
  "/documenti/spazi/DOC",
  "/progetti",
  "/roadmap",
]) {
  test("dimensioni e leggibilità con dati sintetici " + path, async ({ page }, info) => {
    const errors: string[] = [];
    page.on("pageerror", (err) => errors.push(err.message));
    page.on("response", (res) => {
      if (res.status() >= 500) errors.push(res.status() + " " + new URL(res.url()).pathname);
    });
    const start = Date.now();
    await page.goto(path, { waitUntil: "domcontentloaded" });
    await expect(page.locator('[data-testid="page-controls"]:visible').first()).toBeVisible({ timeout: 30000 });
    await page.waitForLoadState("networkidle");
    const nodes = await page.locator("main *").count();
    expect(nodes).toBeLessThan(6000);
    const ms = Date.now() - start;
    await info.attach("misure", { contentType: "application/json", body: JSON.stringify({ path, nodes, ms }) });
    for (const width of [1440, 768, 375]) {
      await page.setViewportSize({ width, height: 940 });
      await page.evaluate(async () => {
        await document.fonts.ready;
        await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
      });
      await expect.poll(() => page.evaluate(misuraLeggibilita)).toEqual([]);
    }
    expect(errors).toEqual([]);
  });
}

test("la sintesi applicativa mantiene i conteggi del cruscotto", async ({ page }) => {
  const key = "ARC-100499";
  const detail = await call(page.request, "GET", "/api/v1/architecture/applications/" + key + "/360");
  const dashboard = await call(page.request, "GET", "/api/v1/devsecops/vuln/dashboard?application=" + key);
  expect(detail.vulns.open).toBeGreaterThan(0);
  for (const field of ["open", "overdue", "soon", "critical_open", "critical_prod", "kev_open", "exceptions"]) {
    expect(detail.vulns[field], field).toBe(dashboard.kpis[field]);
  }
});
