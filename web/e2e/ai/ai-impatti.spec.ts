// Impatti proposti dalla richiesta (funzione «impatti»): nella scheda «Analisi» della richiesta,
// con l'AI accesa, «Proponi gli impatti» elenca le applicazioni proposte con caselle, fonti,
// confidenza e tipo di intervento; «Crea gli impatti selezionati» li apre con il servizio degli
// impatti, «Scarta» li toglie; la resa delle proposte li conta. Senza AI il pulsante non c'è.
// Anche a 375 px, con axe. Fornitore finto, in un'organizzazione creata apposta: niente cambia
// per gli altri test.
import { test, expect, type APIRequestContext, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login, scegli } from "../fixtures";

const axePath = createRequire(import.meta.url).resolve("axe-core/axe.min.js");
test.use({ bypassCSP: true });

async function seriousA11y(page: Page): Promise<unknown[]> {
  await page.addScriptTag({ path: axePath });
  return page.evaluate(async () => {
    // @ts-expect-error axe è globale dopo addScriptTag
    const r = await window.axe.run(document, {
      runOnly: {
        type: "tag",
        values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"],
      },
      resultTypes: ["violations"],
    });
    return r.violations
      .filter((v: { impact: string }) => v.impact === "serious" || v.impact === "critical")
      .map((v: { id: string; help: string; nodes: { target: string[] }[] }) => ({
        id: v.id,
        help: v.help,
        targets: v.nodes.slice(0, 5).map((n) => n.target),
      }));
  });
}

let TENANT = "";
let REQUEST = "";

async function setAI(req: APIRequestContext, on: boolean) {
  await call(req, "PUT", "/api/v1/ai/settings", { enabled: false });
  if (!on) return;
  const v = await call<{ providers: { id: string }[] }>(req, "GET", "/api/v1/ai/settings");
  for (const p of v.providers) await call(req, "DELETE", `/api/v1/ai/providers/${p.id}`);
  const p = await call<{ id: string }>(req, "POST", "/api/v1/ai/providers", {
    kind: "fake",
    name: "Finto e2e",
  });
  await call(req, "PUT", "/api/v1/ai/settings", {
    enabled: true,
    deep: { provider_id: p.id, model: "finto-approfondito" },
  });
}

async function openAnalysis(page: Page) {
  await page.goto(`/e/${REQUEST}?scheda=analisi`);
  return page.getByRole("tabpanel", { name: "Analisi" });
}

test.describe("Impatti proposti dalla richiesta", () => {
  test.describe.configure({ mode: "serial" });

  test.beforeAll(async ({ playwright, baseURL }) => {
    const { req: platform } = await apiAs(playwright, baseURL!, "admin");
    const slug = `aiimp-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
    await createTenant(platform, "Org impatti AI " + slug, slug);
    await platform.dispose();
    TENANT = slug;
    const { req } = await apiAs(playwright, baseURL!, "admin", slug);
    await call(req, "PUT", "/api/v1/tenant/modules", {
      modules: { architecture: true, demand: true },
    });
    await call(req, "POST", "/api/v1/architecture/applications/import", {
      csv:
        "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
        "FE;Frontend area clienti;alta;no;personali;Web;Area clienti\n" +
        "PAY;Modulo pagamenti;alta;sì;finanziari;Payments;Pagamenti\n" +
        "CRM;Anagrafica clienti CRM;media;no;personali;Dati;\n" +
        "REP;Reportistica direzionale;bassa;no;aggregati;Dati;\n",
    });
    const apps = await call<{ items: { id: string; code: string }[] }>(req, "GET", "/api/v1/architecture/applications");
    const app = (c: string) => apps.items.find((a) => a.code === c)!.id;
    const assets = await call<{ items: { id: string; name: string }[] }>(req, "GET", "/api/v1/architecture/assets");
    // Una richiesta passata con due impatti; quella nuova cita l'area clienti e ha già la reportistica.
    const past = await call<{ key: string }>(req, "POST", "/api/v1/demand/requests", {
      title: "Bonifici istantanei dall'app",
    });
    for (const c of ["PAY", "FE"])
      await call(req, "POST", `/api/v1/demand/requests/${past.key}/impacts`, {
        application_id: app(c),
      });
    const br = await call<{ key: string }>(req, "POST", "/api/v1/demand/requests", {
      title: "Nuova area clienti con pagamenti rapidi",
      description: "Vogliamo rifare l'area clienti per pagare in un clic.",
    });
    REQUEST = br.key;
    await call(req, "POST", `/api/v1/demand/requests/${br.key}/assets`, {
      asset_id: assets.items.find((a) => a.name === "Area clienti")!.id,
    });
    await call(req, "POST", `/api/v1/demand/requests/${br.key}/impacts`, {
      application_id: app("REP"),
    });
    await setAI(req, false);
    await req.dispose();
  });

  test("senza AI non ci sono proposte", async ({ page }) => {
    await login(page, "admin", TENANT);
    const panel = await openAnalysis(page);
    await expect(panel.getByRole("row", { name: /Reportistica direzionale/ })).toBeVisible();
    await expect(panel.getByRole("button", { name: "Proponi gli impatti" })).toHaveCount(0);
  });

  test("con l'AI si propongono, si creano e si scartano gli impatti", async ({ page, playwright, baseURL }) => {
    const { req } = await apiAs(playwright, baseURL!, "admin", TENANT);
    await setAI(req, true);
    await req.dispose();
    await login(page, "admin", TENANT);
    const panel = await openAnalysis(page);
    const box = panel.getByTestId("proposte-impatti");
    await box.getByRole("button", { name: "Proponi gli impatti" }).click();
    const items = box.getByTestId("proposta-impatto");
    await expect(items).toHaveCount(3);
    // Già impattata, inesistente: scartate da Regia.
    await expect(box.getByText("2 scartate da Regia")).toBeVisible();
    const fe = items.filter({ hasText: "Frontend area clienti" });
    await expect(fe.getByText("confidenza alta")).toBeVisible();
    await expect(fe.getByText(/asset citato: Area clienti/)).toBeVisible();
    await expect(items.filter({ hasText: "Anagrafica clienti CRM" }).getByText("confidenza media")).toBeVisible();

    // FE com'è, PAY come nuova componente.
    const pay = items.filter({ hasText: "Modulo pagamenti" });
    await fe.getByRole("checkbox").check();
    await pay.getByRole("checkbox").check();
    await scegli(
      pay.getByRole("combobox", {
        name: "Tipo di intervento su Modulo pagamenti",
      }),
      "nuova componente",
    );
    await box.getByRole("button", { name: "Crea gli impatti selezionati (2)" }).click();
    await expect(box.getByText("Creati 2 impatti:")).toBeVisible();
    await expect(panel.getByRole("row", { name: /Modulo pagamenti/ })).toContainText("nuova componente");
    await expect(panel.getByRole("row", { name: /Frontend area clienti/ })).toBeVisible();
    await expect(items).toHaveCount(1);

    // La terza si scarta.
    await items.first().getByRole("checkbox").check();
    await box.getByRole("button", { name: "Scarta", exact: true }).click();
    await expect(box.getByText("1 proposte scartate.")).toBeVisible();
    await expect(items).toHaveCount(0);

    // La resa delle proposte conta gli esiti.
    await page.goto("/configurazione/ai/consumo");
    const row = page.getByTestId("resa-proposte").locator('tr[data-feature="impatti"]');
    await expect(row).toContainText("Impatti dalla richiesta");
    await expect(row.locator("td").nth(2)).toHaveText("2"); // accettate
    await expect(row.locator("td").nth(3)).toHaveText("1"); // modificate
  });

  test("a 375 px le proposte non scorrono in orizzontale e passano axe", async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 });
    await login(page, "admin", TENANT);
    const panel = await openAnalysis(page);
    const box = panel.getByTestId("proposte-impatti");
    await box.getByRole("button", { name: /Proponi (gli impatti|di nuovo)/ }).click();
    await expect(box.getByTestId("proposta-impatto").first()).toBeVisible();
    await expectNoHorizontalScroll(page);
    expect(await seriousA11y(page)).toEqual([]);
  });
});
