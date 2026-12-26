import { expect, test, type Page, type TestInfo } from "@playwright/test";
import { moduleOfPath } from "../src/modules";
import { call, login, networkStalled } from "./fixtures";
import { misuraLeggibilita } from "./readability";
import { measureInPage } from "./visual-check";
import { accediPerVista, staticPages } from "./pages";

// 1474 riproduce il pannello Capability, 768 e 790 includono la barra laterale aperta.
const risoluzioni = [
  [1474, 900],
  [1366, 768],
  [1280, 800],
  [1024, 768],
  [790, 1024],
  [768, 1024],
  [390, 844],
  [350, 700],
];
const viste = [
  "/settings/setup?tab=list",
  "/change/calendar?view=log",
  "/change/calendar?view=log&filter=decisions",
  "/releases?view=planning",
  "/e/PRJ-1",
  "/e/PRJ-1?tab=plan",
  "/e/ARC-6",
  "/e/DEM-3?tab=analysis",
  "/e/DEM-3?tab=requirements",
  "/e/DEM-5",
  "/e/WEB-1",
  "/e/RIS-1",
  "/e/INC-1",
  "/e/CHG-1",
  "/processes/demand_standard",
  "/requests/DEM-3/plan",
  "/compliance?tab=controls",
  "/compliance?tab=evidence",
  "/releases?list=true",
  "/documents/spaces/DOC",
  "/documents/DOC-1",
  "/lists/impacts",
  "/lists/assets",
  "/architecture/map?node=ARC-6",
  "/architecture/map?view=network&node=ARC-6",
  "/architecture?tab=applications",
  "/architecture?tab=asset",
  "/e/ARC-6?tab=security",
];
const dettagli = [
  ["/releases", "devsecops/releases"],
  ["/governance/meetings", "governance/meetings"],
  ["/architecture/diagrams", "architecture/diagrams"],
  ["/test/cycles", "testing/cycles"],
];

function indirizzo(path: string) {
  if (path === "/test" || path.startsWith("/delivery/")) return path + "?space=WEB";
  if (path === "/search") return "/search?q=portale";
  return path;
}

async function stabilizza(page: Page) {
  await page.evaluate(async () => {
    await document.fonts.ready;
    await new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done())));
  });
}

async function verifica(page: Page, info: TestInfo, path: string, utente = "admin") {
  const anomalie: {
    path: string;
    utente: string;
    width: number;
    height: number;
    problemi: ReturnType<typeof misuraLeggibilita>;
  }[] = [];
  for (const [width, height] of risoluzioni) {
    await test.step(`${width} × ${height}`, async () => {
      await page.setViewportSize({ width, height });
      await stabilizza(page);
      let problemi = await page.evaluate(misuraLeggibilita);
      if (!problemi.length) return;
      // Alcune viste sostituiscono la tabella con schede dopo il cambio di media query.
      await stabilizza(page);
      problemi = await page.evaluate(misuraLeggibilita);
      if (!problemi.length) return;
      anomalie.push({ path, utente, width, height, problemi });
      const y = problemi.find((p) => p.righe)?.y ?? 0;
      await page.evaluate((pos) => scrollTo({ top: Math.max(0, pos - 150), behavior: "instant" }), y);
      await info.attach(`leggibilita-${width}x${height}.png`, {
        body: await page.screenshot({ animations: "disabled" }),
        contentType: "image/png",
      });
      await page.evaluate(() => scrollTo({ top: 0, behavior: "instant" }));
    });
  }
  if (anomalie.length) {
    await info.attach("leggibilita.json", {
      body: Buffer.from(JSON.stringify(anomalie, null, 2)),
      contentType: "application/json",
    });
  }
  expect(anomalie, `${path} (${utente})`).toEqual([]);
}

async function apri(page: Page, path: string) {
  const response = await page.goto(path, { waitUntil: "domcontentloaded" });
  expect(response?.ok(), path).toBeTruthy();
  const titolo = page.locator("h1").first();
  await expect(titolo).toBeVisible();
  await networkStalled(page, 2500);
  await expect(titolo).toHaveText(/\S/);
  await expect(titolo).not.toHaveText(
    /^(accedi|accesso negato|pagina non trovata|modulo (spento|disattivato)|errore|caricamento.*)$/i,
  );
  if (path === "/discovery")
    await expect(page.getByTestId("discovery").getByRole("button", { name: "Crea e comincia" })).toBeVisible();
  if (path === "/settings/setup?tab=list") await expect(page.getByTestId("avvio-progress")).toBeVisible();
  expect(new URL(page.url()).pathname).toBe(path.split("?")[0]);
}

test.describe("Leggibilità", { tag: "@readability" }, () => {
  test.use({ reducedMotion: "reduce" });

  test("rileva testo su una lettera per riga e overflow, ammette lo scorrimento locale", async ({ page }) => {
    await page.setContent(`
      <div style="width:0;overflow-wrap:anywhere"><span>Gateway pagamenti</span></div>
      <div style="width:120%;height:4px"></div>
      <div style="overflow:auto"><div style="width:2000px">Tabella larga</div></div>
      <div style="width:105px">Questa frase può andare a capo su molte righe normali.</div>
      <div hidden style="width:6px;word-break:break-all">Elemento nascosto</div>
      <div style="width:6px;word-break:break-all;visibility:hidden">Altro nascosto</div>`);
    expect(await page.evaluate(misuraLeggibilita)).toMatchObject([
      { cause: "pagina più larga della finestra" },
      { cause: "testo compresso", testo: "Gateway pagamenti" },
    ]);
  });

  test("le schede scorrevoli si sovrappongono alle frecce solo nella parte visibile", async ({ page }) => {
    await page.setContent(`<style>button { width:80px; height:44px }</style>
      <div style="display:flex">
        <nav style="width:100px; overflow-x:auto; white-space:nowrap"><button>Pipeline</button><button>Rami</button></nav>
        <button id="next">Avanti</button>
      </div>`);
    const overlaps = async () => (await page.evaluate(measureInPage, 375)).filter((d) => d.tipo === "e");
    expect(await overlaps()).toHaveLength(0);
    await page.locator("#next").evaluate((el) => {
      el.style.marginLeft = "-12px";
    });
    expect(await overlaps()).toHaveLength(1);
  });

  test("tutti i moduli, anche quelli su attivazione, hanno pagine operative in prova", async ({ page }) => {
    await login(page, "admin");
    const { items } = await call<{ items: { key: string; enabled: boolean }[] }>(
      page.request,
      "GET",
      "/api/v1/tenant/modules",
    );
    const moduli = new Set(
      staticPages
        .filter((p) => !p.startsWith("/settings/"))
        .map(moduleOfPath)
        .filter(Boolean),
    );
    expect(items.filter((m) => !m.enabled).map((m) => m.key)).toEqual(["discovery"]);
    expect([...moduli].sort()).toEqual(items.map((m) => m.key).sort());
    expect(staticPages).toContain("/architecture/capability");
    expect(staticPages.length).toBeGreaterThan(100);
  });

  for (const path of [...staticPages.map(indirizzo), ...viste]) {
    const utente = path.startsWith("/portal") ? "richiedente" : "admin";
    test(`${path} · ${utente}`, async ({ page }, info) => {
      await accediPerVista(page, utente, path);
      await apri(page, path);
      await verifica(page, info, path, utente);
    });
  }

  for (const [prefix, api] of dettagli) {
    test(`${prefix}/<id>`, async ({ page }, info) => {
      await login(page, "admin");
      const { items } = await call<{ items: { id: string }[] }>(page.request, "GET", "/api/v1/" + api);
      expect(items[0]?.id, `Manca un esempio per ${prefix}`).toBeTruthy();
      const path = prefix + "/" + items[0].id;
      await apri(page, path);
      await verifica(page, info, path);
    });
  }

  // Stati con testo lungo che il seed non garantisce (dipendono da date e avanzamento).
  test("Report del tempo · costo parziale con ore senza tariffa", async ({ page }, info) => {
    await login(page, "admin");
    const totale = { minutes: 600, estimate: 660, cost_cents: 50000, cost_missing_minutes: 150 };
    await page.route("**/api/v1/work/time/report?*", (route) =>
      route.fulfill({
        json: {
          dim1: "person",
          dim2: "space",
          scope: "all",
          can_cost: true,
          groups: [{ key: "persona", label: "Persona del gruppo di lavoro", capacity: 2400, ...totale }],
          total: { key: "", label: "", ...totale },
        },
      }),
    );
    await apri(page, "/time/report");
    await expect(page.locator("tfoot").getByRole("link", { name: /senza tariffa/i })).toBeVisible();
    await verifica(page, info, "/time/report");
  });

  test("Elenco test · più applicazioni, esito e conteggio", async ({ page }, info) => {
    await login(page, "admin");
    await page.route(/\/api\/v1\/security-tests(?:\?.*)?$/, (route) =>
      route.fulfill({
        json: {
          items: [
            {
              id: "esempio",
              key: "PT-2",
              kind: "audit",
              applications: [{ code: "CRM-CLI" }, { code: "POL-CORE" }],
              stage: "concluded",
              outcome: "passed_with_findings",
              open_findings: 1,
            },
          ],
        },
      }),
    );
    await apri(page, "/security/test");
    await expect(page.getByText(/CRM-CLI, POL-CORE/)).toBeVisible();
    await verifica(page, info, "/security/test");
  });

  test("Documenti · avviso e nomi dei revisori", async ({ page }, info) => {
    await login(page, "admin");
    await page.route("**/api/v1/kb/pages/DOC-1", async (route) => {
      const response = await route.fetch();
      const data = await response.json();
      const persona = { id: "esempio", name: "Revisore dimostrativo" };
      await route.fulfill({
        response,
        json: {
          ...data,
          page: { ...data.page, controlled: true },
          reviewers: [persona],
          approvers: [persona],
        },
      });
    });
    await apri(page, "/documents/DOC-1");
    const panel = page.getByTestId("chi-firma-e-perche");
    await expect(panel.getByText("Revisore dimostrativo").first()).toBeVisible();
    await expect(panel.getByText(/stessa persona/i)).toBeVisible();
    await verifica(page, info, "/documents/DOC-1");
  });

  test("Architettura · dettaglio capability con applicazioni collegate", async ({ page }, info) => {
    await login(page, "arch");
    const path = "/architecture/capability";
    await apri(page, path);
    const nome = /Bonifici e giroconti/i;
    await page.getByRole("button", { name: nome }).first().click();
    const dettaglio = page.getByRole("complementary", { name: nome });
    await expect(dettaglio.locator('a[href^="/e/"]').first()).toBeVisible();
    await verifica(page, info, path, "arch");
  });
});
