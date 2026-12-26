// Database usa e getta creato da global-setup. Non accetta server o dati esterni.
import { test, expect } from "@playwright/test";
import { call, login } from "./fixtures";
import { misuraLeggibilita } from "./readability";

test.skip(process.env.E2E_VOLUME !== "1", "Ambiente separato del job Volumi");
test.beforeEach(async ({ page }) => {
  const me = await login(page, "admin");
  expect(me.tenants.find((t) => t.slug === "demo")?.name).toBe("Assicurazioni Scala · Collaudo");
});

test("daily task counts remain available with a large portfolio", async ({ page }) => {
  const counts = await call<{ total: number }>(page.request, "GET", "/api/v1/todo/count");
  expect(counts.total).toBeGreaterThanOrEqual(0);
});

test("in fondo allo storico ritrovo la versione, il change e il piano", async ({ page }) => {
  test.setTimeout(110000);
  await page.goto("/releases?list=true");
  await expect(page.locator("main tbody tr")).toHaveCount(25);
  await page.getByTestId("page-controls").getByRole("button", { name: "Avanti" }).click();
  await expect(page).toHaveURL(/page=2/);
  const field = page.getByRole("searchbox", { name: "Versione, servizio o applicazione" });
  await field.fill("storico-5000");
  await field.press("Enter");
  await expect(page.locator("main tbody")).toContainText("storico-5000");
  await expect(page).not.toHaveURL(/page=2/);
  await page.getByTestId("filtro-applicazione").click();
  const list = page.getByRole("listbox");
  await expect(list).toBeVisible();
  expect(await list.getByRole("option").count()).toBeLessThanOrEqual(80);
  await page.keyboard.type("SC-500");
  await expect(list.getByRole("option", { name: /SC-500/ })).toBeVisible();
  await page.keyboard.press("Escape");
  await page.goto("/change/calendar?view=log&filter=closed");
  const entries = page.getByTestId("change-register");
  await expect(entries.getByRole("link")).toHaveCount(25);
  await entries.getByRole("button", { name: "Avanti" }).click();
  await expect(entries.getByRole("status")).toContainText("Pagina 2");
  await entries.getByRole("searchbox").fill("CHG-130000");
  await entries.getByRole("searchbox").press("Enter");
  await expect(entries.getByRole("link")).toHaveCount(1);
  await expect(entries.getByRole("link")).toContainText("CHG-130000");
  await page.goto("/releases?view=planning&filter=piano-500");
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
  "/releases",
  "/releases?view=planning",
  "/architecture",
  "/architecture?tab=applications",
  "/architecture/dependencies",
  "/architecture/rationalization",
  "/architecture/continuity/bia",
  "/architecture/capability",
  "/settings/people",
  "/settings/links?state=never",
  "/settings/devsecops",
  "/devsecops/vulnerabilities/prepare",
  "/documents/spaces/DOC",
  "/projects",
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
    // I rilasci in corso sono divisi per chi deve muoversi e ne aprono cinquanta per volta; le altre pagine hanno le pagine.
    const more = page.getByTestId("turn-approve").getByRole("button", { name: /^Mostra altri 50 di \d+$/ });
    // La mappa di Architettura non ha pagine: è pronta quando avverte che con tante applicazioni le frecce si vedono a richiesta.
    const ready =
      path === "/releases"
        ? more
        : path === "/architecture"
          ? page.getByTestId("map-crowded")
          : page.locator('[data-testid="page-controls"]:visible').first();
    await expect(ready).toBeVisible({ timeout: 30000 });
    await page.waitForLoadState("networkidle");
    if (path === "/releases") {
      const rows = page.getByTestId("turn-approve").getByRole("heading", { level: 3 });
      const before = await rows.count();
      await more.click();
      await expect(rows).toHaveCount(before + 50);
      await page.waitForLoadState("networkidle");
    }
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

test("con centinaia di applicazioni la mappa mostra le frecce della sola applicazione scelta", async ({ page }) => {
  await page.goto("/architecture");
  await expect(page.getByTestId("map-crowded")).toBeVisible({ timeout: 30000 });
  const arrows = page.locator('[data-testid="landscape"] path[marker-end]');
  await expect(arrows).toHaveCount(0);
  await page.getByLabel("Trova", { exact: true }).fill("Data warehouse");
  await page.keyboard.press("Enter");
  await expect(page.getByTestId("map-panel")).toContainText("Data warehouse");
  await expect(arrows).not.toHaveCount(0);
  expect(await arrows.count()).toBeLessThan(100);
});

test("la sintesi applicativa mantiene i conteggi del cruscotto", async ({ page }) => {
  const key = "ARC-100499";
  const detail = await call(page.request, "GET", "/api/v1/architecture/applications/" + key + "/360");
  const dashboard = await call(page.request, "GET", "/api/v1/devsecops/vuln/dashboard?application=" + key);
  expect(detail.vulns.open).toBeGreaterThan(0);
  for (const field of ["open", "overdue", "soon", "critical_open", "critical_prod", "kev_open", "exceptions"]) {
    expect(detail.vulns[field], field).toBe(dashboard.kpis[field]);
  }
});

test("lo spazio grande carica un ramo e trova anche l’ultimo documento", async ({ page }, info) => {
  test.setTimeout(90000);
  const hits: string[] = [];
  page.on("request", (r) => {
    if (r.url().includes("/api/v1/kb/spaces/DOC")) hits.push(r.url());
  });
  const pending = page.waitForResponse((r) => r.url().includes("/kb/spaces/DOC?browse=auto"));
  await page.goto("/documents/spaces/DOC");
  const res = await pending;
  const bytes = (await res.body()).length;
  const data = await res.json();
  expect(data.pages.length).toBe(40);
  expect(data.more).toBe(true);
  expect(data.recent.length).toBe(12);
  expect(bytes).toBeLessThan(80000);
  const tree = page.getByTestId("space-branches").first();
  await tree.getByRole("button", { name: "Avanti", exact: true }).click();
  await expect(tree.getByTestId("page-controls").getByRole("status")).toContainText("Pagina 2");
  await tree.getByRole("searchbox").fill("DOC-150000");
  const last = tree.locator('a[href*="DOC-150000"]');
  await expect(last).toBeVisible();
  expect(hits.some((u) => u.endsWith("/kb/spaces/DOC"))).toBe(false);
  await page.screenshot({ path: info.outputPath("ultimo-documento.png") });
  console.log("KB", bytes, "byte", data.space.pages, "pagine");
  await last.click();
  await expect(page).toHaveURL(/DOC-150000/);
});

test("l’anteprima delle condizioni usa lo stesso campione per codice e criticità", async ({ page }) => {
  for (const condition of ["", "criticality: alta, critica", "code: SC-500"]) {
    const t = Date.now();
    const r = await call(page.request, "POST", "/api/v1/requirement-config/preview", {
      condition,
      scope: "application",
    });
    expect(r.items.length).toBe(200);
    if (condition.startsWith("code")) expect(r.items[0].code).toBe("SC-500");
    console.log("ANTEPRIMA", condition, Date.now() - t, "ms");
  }
});

test("le decisioni precedenti si leggono all’apertura e arrivano fino all’ultima pagina", async ({ page }) => {
  const calls: string[] = [];
  page.on("request", (req) => {
    if (req.url().includes("/gate/decisions?")) calls.push(req.url());
  });
  const response = page.waitForResponse((res) => res.url().includes("/gate/decisions?view=summary"));
  await page.goto("/devsecops/gate");
  const groups = await (await response).json();
  expect(groups.items.length).toBeLessThanOrEqual(20);
  expect(groups.items.find((x: { service: string }) => x.service === "premi-rete-1").history.older).toBe(253);
  const history = page
    .locator("main details")
    .filter({ has: page.locator("summary").filter({ hasText: /253 altre decisioni/ }) })
    .first();
  await expect(history.locator("summary").first()).toBeVisible();
  expect(calls.some((url) => url.includes("view=history"))).toBe(false);
  await history.locator("summary").first().click();
  const nav = history.getByTestId("page-controls").first();
  await expect(nav.getByRole("status")).toHaveText("1–25 di 253");
  await nav.getByRole("button", { name: "Ultima pagina" }).click();
  await expect(nav.getByRole("status")).toHaveText("251–253 di 253");
  await expect(nav.getByRole("button", { name: "Avanti" })).toBeDisabled();
  await nav.getByRole("button", { name: "Indietro" }).click();
  await expect(nav.getByRole("status")).toHaveText("226–250 di 253");
  for (const url of calls.filter((u) => u.includes("view=history"))) {
    expect(new URL(url).searchParams.get("limit")).toBe("25");
  }
});

test("la ricerca nei registri riparte dalla prima pagina e trova anche i change meno recenti", async ({ page }) => {
  await page.goto("/settings/devsecops");
  const search = page.getByRole("searchbox", { name: "Cerca per numero o titolo" });
  const registry = page.locator("section").filter({ has: search }).last();
  const nav = registry.getByTestId("page-controls").first();
  await nav.getByRole("button", { name: "Ultima pagina" }).click();
  await expect(nav.getByRole("button", { name: "Avanti" })).toBeDisabled();
  await search.fill("CHG-130000");
  await expect(registry.locator('input[value="CHG-130000"]:not([type=search])')).toBeVisible();
  await expect(registry).toContainText("1–1 di 1");
  await expect(nav).toHaveCount(0);
  await search.clear();
  await expect(nav.getByRole("status")).toContainText("1–25 di");
});
